package token

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token/driver"
	"github.com/ai-go-hub/ai-go-admin/internal/model"

	"github.com/redis/go-redis/v9"
)

// ErrClosed 令牌服务已关闭时返回的错误
var ErrClosed = errors.New("token: 服务已关闭")

// 令牌类型标识
const (
	TypeAdminLogin = "admin_login" // 管理员登录令牌
)

// Driver 令牌存储驱动接口
type Driver interface {
	Create(ctx context.Context, token *model.Token) error
	Get(ctx context.Context, token string) (*model.Token, error)
	Delete(ctx context.Context, token string) error
	Clear(ctx context.Context, userID uint, tokenType string) error
	ClearExpired(ctx context.Context) error
	// ListByUser 列出指定用户指定类型的全部令牌（含已过期但尚未清理的，由实现方过滤）
	ListByUser(ctx context.Context, userID uint, tokenType string) ([]*model.Token, error)
	// ListAll 列出指定类型的全部令牌（含已过期但尚未清理的，由实现方过滤）
	ListAll(ctx context.Context, tokenType string) ([]*model.Token, error)
}

// Service 令牌服务
type Service struct {
	driver    Driver
	closeOnce sync.Once
	closeErr  error
}

// NewService 创建令牌服务
func NewService(driver Driver) *Service {
	return &Service{driver: driver}
}

// Create 创建令牌，入库前自动对 Token 做 SHA256（不修改调用方入参）
func (m *Service) Create(ctx context.Context, token *model.Token) error {
	// 清理过期令牌（Create 为低频操作，使用独立 context 不受请求生命周期影响）
	_ = m.driver.ClearExpired(context.Background())

	cp := *token
	cp.Token = Hash(token.Token)
	return m.driver.Create(ctx, &cp)
}

// Get 获取令牌信息
func (m *Service) Get(ctx context.Context, token string) (*model.Token, error) {
	return m.driver.Get(ctx, Hash(token))
}

// GetHashed 按已哈希的令牌直接获取令牌信息（用于不保存原始令牌的场景）
func (m *Service) GetHashed(ctx context.Context, hashedToken string) (*model.Token, error) {
	return m.driver.Get(ctx, hashedToken)
}

// Check 检查令牌是否存在且未过期
func (m *Service) Check(ctx context.Context, token string) bool {
	t, err := m.Get(ctx, token)
	if err != nil || t == nil {
		return false
	}
	return time.Now().Before(t.ExpiredAt)
}

// Delete 删除令牌
func (m *Service) Delete(ctx context.Context, token string) error {
	return m.driver.Delete(ctx, Hash(token))
}

// Clear 清除指定用户指定类型的所有令牌
func (m *Service) Clear(ctx context.Context, userID uint, tokenType string) error {
	return m.driver.Clear(ctx, userID, tokenType)
}

// ClearExpired 清除全部过期令牌
func (m *Service) ClearExpired(ctx context.Context) error {
	return m.driver.ClearExpired(ctx)
}

// ListByUser 列出指定用户指定类型的全部令牌，按创建时间倒序返回
func (m *Service) ListByUser(ctx context.Context, userID uint, tokenType string) ([]*model.Token, error) {
	return m.driver.ListByUser(ctx, userID, tokenType)
}

// ListAll 列出指定类型的全部令牌，按创建时间倒序返回
func (m *Service) ListAll(ctx context.Context, tokenType string) ([]*model.Token, error) {
	return m.driver.ListAll(ctx, tokenType)
}

// DeleteHashed 按令牌哈希删除令牌（令牌入库前已做 SHA256，此处直接按存储键删除）
func (m *Service) DeleteHashed(ctx context.Context, hashedToken string) error {
	return m.driver.Delete(ctx, hashedToken)
}

// Ping 校验底层驱动连通性；不支持 Ping 的驱动视为空操作
func (m *Service) Ping(ctx context.Context) error {
	if pinger, ok := m.driver.(interface{ Ping(context.Context) error }); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

// RedisPoolStats redis 连接池统计（驱动无关的 plain 数据）
type RedisPoolStats struct {
	TotalConns uint32 `json:"total_conns"` // 总连接数
	IdleConns  uint32 `json:"idle_conns"`  // 空闲连接数
	StaleConns uint32 `json:"stale_conns"` // 过期剔除连接数
	Hits       uint32 `json:"hits"`        // 池命中次数
	Misses     uint32 `json:"misses"`      // 池未命中（新建连接）次数
	Timeouts   uint32 `json:"timeouts"`    // 等待连接超时次数
}

// PoolStats 返回底层 redis 驱动的连接池统计；非 redis 驱动或不支持时返回 nil
func (m *Service) PoolStats() *RedisPoolStats {
	if provider, ok := m.driver.(interface{ PoolStats() *redis.PoolStats }); ok {
		s := provider.PoolStats()
		return &RedisPoolStats{
			TotalConns: s.TotalConns,
			IdleConns:  s.IdleConns,
			StaleConns: s.StaleConns,
			Hits:       s.Hits,
			Misses:     s.Misses,
			Timeouts:   s.Timeouts,
		}
	}
	return nil
}

// Close 关闭底层驱动资源；不支持 Close 的驱动视为空操作
func (m *Service) Close() error {
	m.closeOnce.Do(func() {
		if closer, ok := m.driver.(interface{ Close() error }); ok {
			m.closeErr = closer.Close()
		}
	})
	return m.closeErr
}

// Hash 返回原始令牌入库前使用的 SHA256 十六进制字符串
// 在线会话等场景以哈希作为令牌的安全标识（无法逆推原始令牌）
func Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", sum)
}

// ==================== 全局单例 ====================

var (
	instanceMu sync.Mutex
	instance   *Service
	closed     bool
)

// closedDriver 已关闭后的兜底驱动，避免停机后迟到调用泄漏新资源
type closedDriver struct{}

func (closedDriver) Create(context.Context, *model.Token) error        { return ErrClosed }
func (closedDriver) Get(context.Context, string) (*model.Token, error) { return nil, ErrClosed }
func (closedDriver) Delete(context.Context, string) error              { return ErrClosed }
func (closedDriver) Clear(context.Context, uint, string) error         { return ErrClosed }
func (closedDriver) ClearExpired(context.Context) error                { return ErrClosed }
func (closedDriver) ListByUser(context.Context, uint, string) ([]*model.Token, error) {
	return nil, ErrClosed
}
func (closedDriver) ListAll(context.Context, string) ([]*model.Token, error) {
	return nil, ErrClosed
}

// Manager 返回全局令牌管理器实例，首次调用时根据配置自动初始化
func Manager() *Service {
	instanceMu.Lock()
	defer instanceMu.Unlock()

	if instance != nil {
		return instance
	}
	if closed {
		return NewService(closedDriver{})
	}
	if !config.Initialized() {
		panic("token: 配置尚未初始化")
	}
	instance = NewService(NewDriver(config.Get().Token.Driver))
	return instance
}

// Close 关闭全局令牌管理器实例；未初始化过则标记已关闭并视为空操作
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

// NewDriver 创建存储驱动
func NewDriver(name string) Driver {
	switch name {
	case "redis":
		tokenCfg := config.Get().Token
		cfg := tokenCfg.Redis
		return driver.NewRedis(cfg.Host, cfg.Port, cfg.Username, cfg.Password, cfg.DB, cfg.PoolSize, cfg.TLSEnabled, tokenCfg.Prefix)
	default:
		return driver.NewDatabase()
	}
}
