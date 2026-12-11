package driver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/redisx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

// key 前缀（固定，token 键空间独立于 cache.prefix 配置）
const (
	tokenKeyPrefix = "aigo:token:"
	// 用户索引键格式: aigo:token:idx:<type>:<uid>，set 成员为令牌 sha256
	tokenIdxKeyFormat = "aigo:token:idx:%s:%d"
)

// Redis 基于 Redis 的令牌驱动
//
// 令牌本体 TTL 即剩余有效期，到期自动失效，故 ClearExpired 为空操作；
// 用户索引（set）用于按用户清理令牌（强制下线），其 TTL 只增不减地跟随成员令牌，
// 索引提前过期仅影响按用户清理的精准度，令牌本体仍受自身 TTL 约束。
type Redis struct {
	client *redis.Client
}

// NewRedis 创建 Redis 令牌驱动（go-redis 懒连接，构造时不建立连接）
func NewRedis(host string, port int, username string, password string, db int, poolSize int, tlsEnabled bool) *Redis {
	client := redis.NewClient(&redis.Options{
		Addr:      redisx.Addr(host, port),
		Username:  username,
		Password:  password,
		DB:        db,
		PoolSize:  poolSize,
		TLSConfig: redisx.TLSConfig(host, tlsEnabled),
	})
	return &Redis{client: client}
}

func (r *Redis) key(token string) string {
	return tokenKeyPrefix + token
}

func (r *Redis) idxKey(userID uint, tokenType string) string {
	return fmt.Sprintf(tokenIdxKeyFormat, tokenType, userID)
}

// Create 创建令牌，TTL 取剩余有效期；同时维护用户索引
func (r *Redis) Create(ctx context.Context, t *model.Token) error {
	ttl := time.Until(t.ExpiredAt)
	if ttl <= 0 {
		return fmt.Errorf("token: 令牌过期时间无效: %v", t.ExpiredAt)
	}

	data, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("token: 序列化令牌: %w", err)
	}

	if err := r.client.Set(ctx, r.key(t.Token), data, ttl).Err(); err != nil {
		return err
	}

	// 维护用户索引；索引 TTL 只增不减（避免短时令牌缩短索引寿命）
	idxKey := r.idxKey(t.UserID, t.Type)
	if err := r.client.SAdd(ctx, idxKey, t.Token).Err(); err != nil {
		return err
	}
	if cur, err := r.client.TTL(ctx, idxKey).Result(); err == nil && cur < ttl {
		_ = r.client.Expire(ctx, idxKey, ttl).Err()
	}
	return nil
}

// Get 获取令牌信息，不存在或已过期（TTL 自动失效）返回 nil
func (r *Redis) Get(ctx context.Context, token string) (*model.Token, error) {
	data, err := r.client.Get(ctx, r.key(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var t model.Token
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("token: 反序列化令牌: %w", err)
	}
	// model.Token.Token 的 json tag 为 '-' 不参与序列化，按存储键回填
	t.Token = token
	return &t, nil
}

// Delete 删除令牌（索引中的残留成员无害，Clear 时对不存在键的删除是空操作）
func (r *Redis) Delete(ctx context.Context, token string) error {
	return r.client.Del(ctx, r.key(token)).Err()
}

// Clear 清除指定用户指定类型的所有令牌
func (r *Redis) Clear(ctx context.Context, userID uint, tokenType string) error {
	idxKey := r.idxKey(userID, tokenType)
	members, err := r.client.SMembers(ctx, idxKey).Result()
	if err != nil {
		return err
	}

	keys := make([]string, 0, len(members)+1)
	for _, m := range members {
		keys = append(keys, r.key(m))
	}
	keys = append(keys, idxKey)
	return r.client.Del(ctx, keys...).Err()
}

// ClearExpired 清除过期令牌：Redis 驱动依赖 TTL 自动过期，无需清理
func (r *Redis) ClearExpired(ctx context.Context) error {
	return nil
}
