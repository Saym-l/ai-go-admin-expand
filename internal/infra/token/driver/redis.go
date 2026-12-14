package driver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/redisx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

const defaultTokenPrefix = "aigo:token:"

// createTokenScript 单次 RTT 原子完成：写入令牌本体 + 修剪已过期索引成员 + 写入 ZSet 索引 + 只增不减顺延索引 TTL
//
// 平滑兼容旧版本 Set 索引：若已有键类型为非 zset，先删除后重建为 zset，避免升级窗口报 WRONGTYPE。
var createTokenScript = redis.NewScript(`
redis.call('SET', KEYS[1], ARGV[1], 'PX', tonumber(ARGV[2]))
local ktype = redis.call('TYPE', KEYS[2]).ok
if ktype ~= 'none' and ktype ~= 'zset' then
	redis.call('DEL', KEYS[2])
end
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', tonumber(ARGV[5]))
redis.call('ZADD', KEYS[2], tonumber(ARGV[4]), ARGV[3])
local pttl = redis.call('PTTL', KEYS[2])
if pttl < tonumber(ARGV[2]) then
	redis.call('PEXPIRE', KEYS[2], tonumber(ARGV[2]))
end
return 1
`)

// Redis 基于 Redis 的令牌驱动
//
// 令牌本体 TTL 即剩余有效期，到期自动失效，故 ClearExpired 为空操作；
// 用户索引使用 ZSet（member=令牌 sha256，score=过期毫秒时间戳），写入时原子修剪过期成员，
// 防止活跃账号长期续期导致索引无限膨胀为 BigKey。
type Redis struct {
	client *redis.Client
	prefix string
}

// NewRedis 创建 Redis 令牌驱动（go-redis 懒连接，构造时不建立连接）
func NewRedis(host string, port int, username string, password string, db int, poolSize int, tlsEnabled bool, prefix string) *Redis {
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
	return NewRedisWithClient(client, prefix)
}

// NewRedisWithClient 使用已有 Redis 客户端创建令牌驱动（便于测试注入）
func NewRedisWithClient(client *redis.Client, prefix string) *Redis {
	if strings.TrimSpace(prefix) == "" {
		prefix = defaultTokenPrefix
	}
	return &Redis{client: client, prefix: prefix}
}

func (r *Redis) key(token string) string {
	return r.prefix + token
}

func (r *Redis) idxKey(userID uint, tokenType string) string {
	return fmt.Sprintf("%sidx:%s:%d", r.prefix, tokenType, userID)
}

// Ping 检测 Redis 连通性
func (r *Redis) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

// PoolStats 返回连接池统计
func (r *Redis) PoolStats() *redis.PoolStats {
	return r.client.PoolStats()
}

// Close 关闭 Redis 连接池
func (r *Redis) Close() error {
	return r.client.Close()
}

// Create 原子创建令牌并维护用户 ZSet 索引
func (r *Redis) Create(ctx context.Context, t *model.Token) error {
	now := time.Now()
	ttl := t.ExpiredAt.Sub(now)
	if ttl <= 0 {
		return fmt.Errorf("token: 令牌过期时间无效: %v", t.ExpiredAt)
	}
	ttlMs := ttl.Milliseconds()
	if ttlMs < 1 {
		ttlMs = 1
	}

	data, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("token: 序列化令牌: %w", err)
	}

	idxKey := r.idxKey(t.UserID, t.Type)
	return createTokenScript.Run(
		ctx,
		r.client,
		[]string{r.key(t.Token), idxKey},
		data,
		ttlMs,
		t.Token,
		t.ExpiredAt.UnixMilli(),
		now.UnixMilli(),
	).Err()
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

// Delete 删除令牌，并顺手从用户索引移除该成员
func (r *Redis) Delete(ctx context.Context, token string) error {
	data, err := r.client.GetDel(ctx, r.key(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return err
	}

	var t model.Token
	if err := json.Unmarshal(data, &t); err == nil && t.UserID > 0 && t.Type != "" {
		// 索引移除失败不影响注销主流程（且 ZSet 下次写入也会自动修剪过期成员）
		_ = r.client.ZRem(ctx, r.idxKey(t.UserID, t.Type), token).Err()
	}
	return nil
}

// Clear 清除指定用户指定类型的所有令牌（兼容 ZSet 与旧版本 Set 索引）
func (r *Redis) Clear(ctx context.Context, userID uint, tokenType string) error {
	idxKey := r.idxKey(userID, tokenType)
	members, err := r.client.ZRange(ctx, idxKey, 0, -1).Result()
	if err != nil {
		if strings.Contains(err.Error(), "WRONGTYPE") {
			members, err = r.client.SMembers(ctx, idxKey).Result()
		}
		if err != nil {
			return err
		}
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

// ListByUser 列出指定用户指定类型的全部令牌（兼容 ZSet 与旧版本 Set 索引）
// 索引成员对应的令牌本体可能已过期被 Redis 自动淘汰，此类成员在返回结果中过滤并顺手从索引移除
func (r *Redis) ListByUser(ctx context.Context, userID uint, tokenType string) ([]*model.Token, error) {
	return r.listByIdxKeys(ctx, []string{r.idxKey(userID, tokenType)})
}

// ListAll 列出指定类型的全部令牌
// SCAN 遍历该类型的全部用户索引键后批量取本体；在线会话等后台管理场景使用，数据量与在线管理员规模相当
func (r *Redis) ListAll(ctx context.Context, tokenType string) ([]*model.Token, error) {
	match := fmt.Sprintf("%sidx:%s:*", r.prefix, tokenType)
	var idxKeys []string
	var cursor uint64
	for {
		keys, next, err := r.client.Scan(ctx, cursor, match, 200).Result()
		if err != nil {
			return nil, err
		}
		idxKeys = append(idxKeys, keys...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	if len(idxKeys) == 0 {
		return nil, nil
	}
	return r.listByIdxKeys(ctx, idxKeys)
}

// listByIdxKeys 按用户索引键列表批量取出全部令牌本体，按创建时间倒序返回
// 索引成员对应的令牌本体可能已过期被 Redis 自动淘汰，此类成员在返回结果中过滤并顺手从索引移除
func (r *Redis) listByIdxKeys(ctx context.Context, idxKeys []string) ([]*model.Token, error) {
	// 汇总全部索引成员（member=令牌 sha256），并记录成员所属的索引键以便清理残留
	type memberRef struct {
		member string
		idxKey string
	}
	var refs []memberRef
	for _, idxKey := range idxKeys {
		members, err := r.client.ZRange(ctx, idxKey, 0, -1).Result()
		if err != nil {
			if strings.Contains(err.Error(), "WRONGTYPE") {
				members, err = r.client.SMembers(ctx, idxKey).Result()
			}
			if err != nil {
				return nil, err
			}
		}
		for _, m := range members {
			refs = append(refs, memberRef{member: m, idxKey: idxKey})
		}
	}
	if len(refs) == 0 {
		return nil, nil
	}

	// 单次流水线批量取令牌本体，避免逐成员 RTT
	type entry struct {
		memberRef
		cmd *redis.StringCmd
	}
	pipe := r.client.Pipeline()
	entries := make([]entry, 0, len(refs))
	for _, ref := range refs {
		entries = append(entries, entry{memberRef: ref, cmd: pipe.Get(ctx, r.key(ref.member))})
	}
	// Exec 返回首个错误，此处逐条检查各自错误，忽略 Exec 汇总错误
	_, _ = pipe.Exec(ctx)

	out := make([]*model.Token, 0, len(entries))
	stale := make(map[string][]any)
	for _, e := range entries {
		data, err := e.cmd.Bytes()
		if errors.Is(err, redis.Nil) {
			// 本体已过期淘汰但索引成员残留（尚未被写入路径修剪）
			stale[e.idxKey] = append(stale[e.idxKey], e.member)
			continue
		}
		if err != nil {
			return nil, err
		}
		var t model.Token
		if err := json.Unmarshal(data, &t); err != nil {
			// 数据损坏的条目视为残留一并清理
			stale[e.idxKey] = append(stale[e.idxKey], e.member)
			continue
		}
		t.Token = e.member
		out = append(out, &t)
	}
	for idxKey, members := range stale {
		// 索引清理失败不影响列表主流程
		_ = r.client.ZRem(ctx, idxKey, members...).Err()
	}

	// 按创建时间倒序
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}
