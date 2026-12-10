package driver

import (
	"context"
	"sync"
	"time"
)

// memoryItem 内存缓存条目，expiredAt 为零值表示永不过期
type memoryItem struct {
	val       []byte
	expiredAt time.Time
}

// Memory 内存缓存驱动，数据仅存于当前进程，仅适用单实例部署
type Memory struct {
	mu    sync.RWMutex
	items map[string]memoryItem
}

// NewMemory 创建内存缓存驱动，cleanupInterval 为过期键清理周期（<=0 时按 60 秒计）
func NewMemory(cleanupInterval time.Duration) *Memory {
	if cleanupInterval <= 0 {
		cleanupInterval = time.Minute
	}
	m := &Memory{items: make(map[string]memoryItem)}
	go m.cleanupLoop(cleanupInterval)
	return m
}

// Get 获取键值，ok=false 表示键不存在或已过期
func (m *Memory) Get(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.RLock()
	item, ok := m.items[key]
	m.mu.RUnlock()
	if !ok || item.expired() {
		return nil, false, nil
	}
	return copyBytes(item.val), true, nil
}

// Set 设置键值，ttl<=0 表示永不过期
func (m *Memory) Set(_ context.Context, key string, val []byte, ttl time.Duration) error {
	item := memoryItem{val: copyBytes(val)}
	if ttl > 0 {
		item.expiredAt = time.Now().Add(ttl)
	}
	m.mu.Lock()
	m.items[key] = item
	m.mu.Unlock()
	return nil
}

// Delete 删除键，键不存在时不报错
func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	delete(m.items, key)
	m.mu.Unlock()
	return nil
}

// GetDelete 原子地获取并删除键（一次性消费语义）
func (m *Memory) GetDelete(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	item, ok := m.items[key]
	if ok {
		delete(m.items, key)
	}
	m.mu.Unlock()
	if !ok || item.expired() {
		return nil, false, nil
	}
	return copyBytes(item.val), true, nil
}

// expired 判断条目是否已过期
func (item memoryItem) expired() bool {
	return !item.expiredAt.IsZero() && time.Now().After(item.expiredAt)
}

// cleanupLoop 周期清理过期键，防止长期不再访问的过期键滞留内存
func (m *Memory) cleanupLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		m.mu.Lock()
		for key, item := range m.items {
			if item.expired() {
				delete(m.items, key)
			}
		}
		m.mu.Unlock()
	}
}

// copyBytes 复制字节切片，避免调用方与缓存共享底层数组互相影响
func copyBytes(b []byte) []byte {
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}
