package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache/driver"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
)

// ErrClosed 缓存服务已关闭时返回的错误
var ErrClosed = errors.New("cache: 服务已关闭")

// Driver 缓存存储驱动接口
type Driver interface {
	// Get 获取键值，ok=false 表示键不存在或已过期
	Get(ctx context.Context, key string) (val []byte, ok bool, err error)
	// Set 设置键值，ttl<=0 表示永不过期
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
	// Delete 删除键，键不存在时不报错
	Delete(ctx context.Context, key string) error
	// GetDelete 原子地获取并删除键（一次性消费语义）
	GetDelete(ctx context.Context, key string) (val []byte, ok bool, err error)
	// Clear 删除指定前缀的全部键
	Clear(ctx context.Context, prefix string) error
}

// Service 缓存服务，在驱动之上提供统一的 key 前缀
type Service struct {
	driver    Driver
	prefix    string
	closeOnce sync.Once
	closeErr  error
}

// NewService 创建缓存服务
func NewService(driver Driver, prefix string) *Service {
	return &Service{driver: driver, prefix: prefix}
}

// Get 获取键值
func (s *Service) Get(ctx context.Context, key string) ([]byte, bool, error) {
	return s.driver.Get(ctx, s.prefix+key)
}

// Set 设置键值，ttl<=0 表示永不过期
func (s *Service) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	return s.driver.Set(ctx, s.prefix+key, val, ttl)
}

// Delete 删除键
func (s *Service) Delete(ctx context.Context, key string) error {
	return s.driver.Delete(ctx, s.prefix+key)
}

// GetDelete 原子地获取并删除键（一次性消费语义）
func (s *Service) GetDelete(ctx context.Context, key string) ([]byte, bool, error) {
	return s.driver.GetDelete(ctx, s.prefix+key)
}

// Clear 清理当前缓存前缀下的全部键
func (s *Service) Clear(ctx context.Context) error {
	return s.driver.Clear(ctx, s.prefix)
}

// Ping 校验底层驱动连通性；不支持 Ping 的驱动视为空操作
func (s *Service) Ping(ctx context.Context) error {
	if pinger, ok := s.driver.(interface{ Ping(context.Context) error }); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

// Close 关闭底层驱动资源；不支持 Close 的驱动视为空操作
func (s *Service) Close() error {
	s.closeOnce.Do(func() {
		if closer, ok := s.driver.(interface{ Close() error }); ok {
			s.closeErr = closer.Close()
		}
	})
	return s.closeErr
}

// ==================== 泛型包装（JSON 序列化） ====================

// Get 获取缓存并 JSON 反序列化为 T，ok=false 表示键不存在或已过期
func Get[T any](ctx context.Context, key string) (val T, ok bool, err error) {
	data, ok, err := Manager().Get(ctx, key)
	if err != nil || !ok {
		return val, ok, err
	}
	if err := json.Unmarshal(data, &val); err != nil {
		return val, false, fmt.Errorf("cache: 反序列化键 %q: %w", key, err)
	}
	return val, true, nil
}

// Set 将值 JSON 序列化后写入缓存，ttl<=0 表示永不过期
func Set[T any](ctx context.Context, key string, value T, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache: 序列化键 %q: %w", key, err)
	}
	return Manager().Set(ctx, key, data, ttl)
}

// GetDelete 原子地获取并删除键（一次性消费语义），值 JSON 反序列化为 T
func GetDelete[T any](ctx context.Context, key string) (val T, ok bool, err error) {
	data, ok, err := Manager().GetDelete(ctx, key)
	if err != nil || !ok {
		return val, ok, err
	}
	if err := json.Unmarshal(data, &val); err != nil {
		return val, false, fmt.Errorf("cache: 反序列化键 %q: %w", key, err)
	}
	return val, true, nil
}

// Delete 删除键
func Delete(ctx context.Context, key string) error {
	return Manager().Delete(ctx, key)
}

// ==================== 全局单例 ====================

var (
	instanceMu sync.Mutex
	instance   *Service
	closed     bool
)

// closedDriver 已关闭后的兜底驱动，避免停机后迟到调用泄漏新资源或空指针 panic
type closedDriver struct{}

func (closedDriver) Get(context.Context, string) ([]byte, bool, error)        { return nil, false, ErrClosed }
func (closedDriver) Set(context.Context, string, []byte, time.Duration) error { return ErrClosed }
func (closedDriver) Delete(context.Context, string) error                     { return ErrClosed }
func (closedDriver) GetDelete(context.Context, string) ([]byte, bool, error) {
	return nil, false, ErrClosed
}
func (closedDriver) Clear(context.Context, string) error { return ErrClosed }

// Manager 返回全局缓存实例，首次调用时根据配置自动初始化
func Manager() *Service {
	instanceMu.Lock()
	defer instanceMu.Unlock()

	if instance != nil {
		return instance
	}
	if closed {
		return NewService(closedDriver{}, "")
	}
	if !config.Initialized() {
		panic("cache: 配置尚未初始化")
	}
	cfg := config.Get().Cache
	instance = NewService(NewDriver(cfg), cfg.Prefix)
	return instance
}

// Close 关闭全局缓存实例；未初始化过则标记已关闭并视为空操作
func Close() error {
	instanceMu.Lock()
	closed = true
	svc := instance
	instance = nil
	instanceMu.Unlock()

	if svc == nil {
		return nil
	}
	return svc.Close()
}

// NewDriver 根据配置创建缓存驱动
func NewDriver(cfg config.CacheConfig) Driver {
	switch cfg.Driver {
	case "redis":
		return driver.NewRedis(cfg.Redis.Host, cfg.Redis.Port, cfg.Redis.Username, cfg.Redis.Password, cfg.Redis.DB, cfg.Redis.PoolSize, cfg.Redis.TLSEnabled)
	default:
		return driver.NewMemory(time.Duration(cfg.Memory.CleanupInterval)*time.Second, cfg.Memory.MaxEntries)
	}
}
