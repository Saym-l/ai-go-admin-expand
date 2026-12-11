package driver

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// memoryItem 内存缓存条目，expiredAt 为零值表示永不过期
type memoryItem struct {
	key       string
	val       []byte
	expiredAt time.Time
}

// Memory 内存缓存驱动，数据仅存于当前进程，仅适用单实例部署
type Memory struct {
	mu         sync.Mutex
	items      map[string]*list.Element
	lru        *list.List
	maxEntries int
	stopCh     chan struct{}
	closeOnce  sync.Once
}

// NewMemory 创建内存缓存驱动，cleanupInterval 为过期键清理周期（<=0 时按 60 秒计）；
// maxEntries 为最大缓存条目数（<=0 表示不限制），超出后按 LRU 淘汰
func NewMemory(cleanupInterval time.Duration, maxEntries int) *Memory {
	if cleanupInterval <= 0 {
		cleanupInterval = time.Minute
	}
	m := &Memory{
		items:      make(map[string]*list.Element),
		lru:        list.New(),
		maxEntries: maxEntries,
		stopCh:     make(chan struct{}),
	}
	go m.cleanupLoop(cleanupInterval)
	return m
}

// Get 获取键值，ok=false 表示键不存在或已过期
func (m *Memory) Get(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	element, ok := m.items[key]
	if !ok {
		return nil, false, nil
	}
	item := element.Value.(*memoryItem)
	if item.expired() {
		m.removeElement(element)
		return nil, false, nil
	}
	m.lru.MoveToFront(element)
	return copyBytes(item.val), true, nil
}

// Set 设置键值，ttl<=0 表示永不过期
func (m *Memory) Set(_ context.Context, key string, val []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if element, ok := m.items[key]; ok {
		item := element.Value.(*memoryItem)
		item.val = copyBytes(val)
		item.expiredAt = time.Time{}
		if ttl > 0 {
			item.expiredAt = time.Now().Add(ttl)
		}
		m.lru.MoveToFront(element)
	} else {
		item := &memoryItem{key: key, val: copyBytes(val)}
		if ttl > 0 {
			item.expiredAt = time.Now().Add(ttl)
		}
		m.items[key] = m.lru.PushFront(item)
	}
	m.evictOverflow()
	return nil
}

// Delete 删除键，键不存在时不报错
func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if element, ok := m.items[key]; ok {
		m.removeElement(element)
	}
	return nil
}

// GetDelete 原子地获取并删除键（一次性消费语义）
func (m *Memory) GetDelete(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	element, ok := m.items[key]
	if !ok {
		return nil, false, nil
	}
	item := element.Value.(*memoryItem)
	m.removeElement(element)
	if item.expired() {
		return nil, false, nil
	}
	return copyBytes(item.val), true, nil
}

// Close 停止后台过期键清理 goroutine
func (m *Memory) Close() error {
	m.closeOnce.Do(func() {
		close(m.stopCh)
	})
	return nil
}

// expired 判断条目是否已过期
func (item memoryItem) expired() bool {
	return !item.expiredAt.IsZero() && !time.Now().Before(item.expiredAt)
}

// removeElement 移除链表元素与索引（调用方必须持有锁）
func (m *Memory) removeElement(element *list.Element) {
	item := element.Value.(*memoryItem)
	delete(m.items, item.key)
	m.lru.Remove(element)
}

// evictOverflow 按 LRU 淘汰超出容量的条目（调用方必须持有锁）
func (m *Memory) evictOverflow() {
	if m.maxEntries <= 0 {
		return
	}
	for len(m.items) > m.maxEntries {
		back := m.lru.Back()
		if back == nil {
			return
		}
		m.removeElement(back)
	}
}

// cleanupLoop 周期清理过期键，防止长期不再访问的过期键滞留内存
func (m *Memory) cleanupLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.mu.Lock()
			for _, element := range m.items {
				if element.Value.(*memoryItem).expired() {
					m.removeElement(element)
				}
			}
			m.mu.Unlock()
		case <-m.stopCh:
			return
		}
	}
}

// copyBytes 复制字节切片，避免调用方与缓存共享底层数组互相影响
func copyBytes(b []byte) []byte {
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}
