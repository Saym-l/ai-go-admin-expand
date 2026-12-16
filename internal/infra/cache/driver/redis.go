package driver

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/redisx"
)

// Redis 缓存驱动，数据存于 Redis，支持多实例部署共享
type Redis struct {
	client *redis.Client
}

// NewRedis 创建 Redis 缓存驱动（go-redis 懒连接，构造时不建立连接）
func NewRedis(host string, port int, username string, password string, db int, poolSize int, tlsEnabled bool) *Redis {
	client := redis.NewClient(&redis.Options{
		Addr:         redisx.Addr(host, port),
		Username:     username,
		Password:     password,
		DB:           db,
		PoolSize:     poolSize,
		TLSConfig:    redisx.TLSConfig(host, tlsEnabled),
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})
	return &Redis{client: client}
}

// Ping 检测 Redis 连通性
func (r *Redis) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

// Get 获取键值，ok=false 表示键不存在或已过期
func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	val, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

// Set 设置键值，ttl<=0 表示永不过期（与 Redis SET 语义一致）
func (r *Redis) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if ttl < 0 {
		ttl = 0
	}
	return r.client.Set(ctx, key, val, ttl).Err()
}

// Delete 删除键，键不存在时不报错
func (r *Redis) Delete(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}

// GetDelete 原子地获取并删除键（一次性消费语义），依赖 Redis 6.2+ 的 GETDEL 命令
func (r *Redis) GetDelete(ctx context.Context, key string) ([]byte, bool, error) {
	val, err := r.client.GetDel(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

// Clear 通过游标扫描删除指定前缀的全部键，避免阻塞 Redis 的 KEYS 命令
func (r *Redis) Clear(ctx context.Context, prefix string) error {
	if prefix == "" {
		return errors.New("cache: 清理前缀不能为空")
	}

	const batchSize = 500
	var keys []string
	var cursor uint64
	for {
		batch, next, err := r.client.Scan(ctx, cursor, prefix+"*", batchSize).Result()
		if err != nil {
			return err
		}
		keys = append(keys, batch...)
		cursor = next
		if cursor == 0 {
			break
		}
	}

	for i := 0; i < len(keys); i += batchSize {
		end := min(i+batchSize, len(keys))
		if err := r.client.Unlink(ctx, keys[i:end]...).Err(); err != nil {
			return err
		}
	}
	return nil
}

// Close 关闭 Redis 连接池
func (r *Redis) Close() error {
	return r.client.Close()
}
