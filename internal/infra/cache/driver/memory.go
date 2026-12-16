package driver

import (
	"container/list"
	"context"
	"strings"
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
	doneCh     chan struct{}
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
		doneCh:     make(chan struct{}),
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

// Clear 删除指定前缀的全部键；prefix 为空时清空全部键
func (m *Memory) Clear(_ context.Context, prefix string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for key, element := range m.items {
		if strings.HasPrefix(key, prefix) {
			m.removeElement(element)
		}
	}
	return nil
}

// Close 停止后台过期键清理 goroutine 并等待退出，释放内存引用
func (m *Memory) Close() error {
	m.closeOnce.Do(func() {
		close(m.stopCh)
		<-m.doneCh
		m.mu.Lock()
		m.items = make(map[string]*list.Element)
		m.lru.Init()
		m.mu.Unlock()
	})
	return nil
}

// expired 判断条目当前是否已过期
func (item memoryItem) expired() bool {
	return item.expiredAtTime(time.Now())
}

// expiredAtTime 按给定基准时间判断条目是否已过期（避免循环内重复调用 time.Now）
func (item memoryItem) expiredAtTime(now time.Time) bool {
	return !item.expiredAt.IsZero() && !now.Before(item.expiredAt)
}

// removeElement 移除链表元素与索引（调用方必须持有锁）
func (m *Memory) removeElement(element *list.Element) {
	item := element.Value.(*memoryItem)
	delete(m.items, item.key)
	m.lru.Remove(element)
}

// sweepExpiredLocked 清理当前已过期的全部条目（调用方必须持有锁）
func (m *Memory) sweepExpiredLocked(now time.Time) {
	for _, element := range m.items {
		if element.Value.(*memoryItem).expiredAtTime(now) {
			m.removeElement(element)
		}
	}
}

// evictOverflow 超出容量时优先清理过期条目，仍超容再按 LRU 淘汰（调用方必须持有锁）
func (m *Memory) evictOverflow() {
	if m.maxEntries <= 0 || len(m.items) <= m.maxEntries {
		return
	}
	// 不在写入热路径做 O(N) 全量过期扫描；仅从淘汰端有界采样少量条目，
	// 优先清理已过期僵尸键，仍超容再按 LRU 淘汰
	const maxExpiredScan = 32
	probe := m.lru.Back()
	for scanned := 0; probe != nil && scanned < maxExpiredScan; scanned++ {
		item := probe.Value.(*memoryItem)
		if item.expired() {
			m.removeElement(probe)
			break
		}
		probe = probe.Prev()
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
	defer close(m.doneCh)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			now := time.Now()
			m.mu.Lock()
			m.sweepExpiredLocked(now)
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
