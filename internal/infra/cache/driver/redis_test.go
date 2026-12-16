package driver

import (
	"context"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

// newTestRedis 使用 miniredis 创建隔离的测试实例，避免依赖外部环境中的真实 Redis 服务
func newTestRedis(t *testing.T) (*Redis, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	host, portStr, err := net.SplitHostPort(mr.Addr())
	if err != nil {
		t.Fatalf("解析 miniredis 地址: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("解析 miniredis 端口: %v", err)
	}
	r := NewRedis(host, port, "", "", 0, 10, false)
	t.Cleanup(func() { _ = r.Close() })
	return r, mr
}

// TestRedisSetGet 校验基本的写入与读取
func TestRedisSetGet(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	if err := r.Set(ctx, "test:k1", []byte("v1"), time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	defer r.Delete(ctx, "test:k1")

	val, ok, err := r.Get(ctx, "test:k1")
	if err != nil || !ok {
		t.Fatalf("Get = (%q, %v, %v), 期望 (v1, true, nil)", val, ok, err)
	}
	if string(val) != "v1" {
		t.Fatalf("Get = %q, 期望 v1", val)
	}
}

// TestRedisGetMissing 校验读取不存在的键返回 ok=false 且无错误
func TestRedisGetMissing(t *testing.T) {
	r, _ := newTestRedis(t)

	val, ok, err := r.Get(context.Background(), "test:not-exists")
	if err != nil || ok || val != nil {
		t.Fatalf("Get 不存在键 = (%q, %v, %v), 期望 (nil, false, nil)", val, ok, err)
	}
}

// TestRedisTTLExpire 校验带 TTL 的键到期后不可读
func TestRedisTTLExpire(t *testing.T) {
	r, mr := newTestRedis(t)
	ctx := context.Background()

	_ = r.Set(ctx, "test:ttl", []byte("v"), time.Second)
	if _, ok, _ := r.Get(ctx, "test:ttl"); !ok {
		t.Fatal("TTL 内读取应命中")
	}
	mr.FastForward(2 * time.Second)
	if _, ok, _ := r.Get(ctx, "test:ttl"); ok {
		t.Fatal("TTL 过期后读取应未命中")
	}
}

// TestRedisNoExpiry 校验 ttl<=0 的键写入为持久键（无过期时间）
func TestRedisNoExpiry(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	for _, ttl := range []time.Duration{0, -time.Second} {
		_ = r.Set(ctx, "test:forever", []byte("v"), ttl)
		pttl, err := r.client.PTTL(ctx, "test:forever").Result()
		if err != nil {
			t.Fatalf("PTTL: %v", err)
		}
		if pttl != -1 {
			t.Fatalf("ttl=%v 写入后 PTTL = %v, 期望 -1（持久键）", ttl, pttl)
		}
	}
	r.Delete(ctx, "test:forever")
}

// TestRedisGetDelete 校验一次性消费语义：首读命中且键被删除
func TestRedisGetDelete(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	_ = r.Set(ctx, "test:once", []byte("v"), time.Minute)
	val, ok, _ := r.GetDelete(ctx, "test:once")
	if !ok || string(val) != "v" {
		t.Fatalf("首次 GetDelete = (%q, %v), 期望 (v, true)", val, ok)
	}
	if _, ok, _ := r.GetDelete(ctx, "test:once"); ok {
		t.Fatal("二次 GetDelete 应未命中")
	}
}

// TestRedisConcurrentConsume 校验并发消费同一键时只有一路命中（GETDEL 原子性）
func TestRedisConcurrentConsume(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	_ = r.Set(ctx, "test:race", []byte("v"), time.Minute)
	const n = 50
	var wg sync.WaitGroup
	hits := make(chan struct{}, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok, _ := r.GetDelete(ctx, "test:race"); ok {
				hits <- struct{}{}
			}
		}()
	}
	wg.Wait()
	close(hits)
	if count := len(hits); count != 1 {
		t.Fatalf("并发消费命中数 = %d, 期望 1", count)
	}
}

// TestRedisClearByPrefix 校验按前缀清理、保留其他键，且拒绝空前缀避免误删
func TestRedisClearByPrefix(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	_ = r.Set(ctx, "test:clear:1", []byte("1"), time.Minute)
	_ = r.Set(ctx, "test:clear:2", []byte("2"), time.Minute)
	_ = r.Set(ctx, "other:keep", []byte("3"), time.Minute)

	if err := r.Clear(ctx, ""); err == nil {
		t.Fatal("空前缀清理应报错")
	}
	if _, ok, _ := r.Get(ctx, "test:clear:1"); !ok {
		t.Fatal("空前缀清理失败后不应删除任何键")
	}

	if err := r.Clear(ctx, "test:clear:"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, ok, _ := r.Get(ctx, "test:clear:1"); ok {
		t.Fatal("test:clear:1 应被清理")
	}
	if _, ok, _ := r.Get(ctx, "test:clear:2"); ok {
		t.Fatal("test:clear:2 应被清理")
	}
	if val, ok, _ := r.Get(ctx, "other:keep"); !ok || string(val) != "3" {
		t.Fatalf("其他前缀键应保留: (%q, %v)", val, ok)
	}
}
