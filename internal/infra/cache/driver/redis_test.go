package driver

import (
	"context"
	"net"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

// newTestRedis 创建测试用 Redis 驱动，地址取环境变量 TEST_REDIS_ADDR（默认 127.0.0.1:16379），
// 不可连接时跳过测试（该测试依赖真实 Redis 服务，属集成测试）
func newTestRedis(t *testing.T) *Redis {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:16379"
	}
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	r := NewRedis(host, port, "", 0, 10)
	if err := r.client.Ping(context.Background()).Err(); err != nil {
		t.Skipf("Redis 不可用（%s）: %v", addr, err)
	}
	return r
}

// TestRedisSetGet 校验基本的写入与读取
func TestRedisSetGet(t *testing.T) {
	r := newTestRedis(t)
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
	r := newTestRedis(t)

	val, ok, err := r.Get(context.Background(), "test:not-exists")
	if err != nil || ok || val != nil {
		t.Fatalf("Get 不存在键 = (%q, %v, %v), 期望 (nil, false, nil)", val, ok, err)
	}
}

// TestRedisTTLExpire 校验带 TTL 的键到期后不可读
func TestRedisTTLExpire(t *testing.T) {
	r := newTestRedis(t)
	ctx := context.Background()

	_ = r.Set(ctx, "test:ttl", []byte("v"), time.Second)
	if _, ok, _ := r.Get(ctx, "test:ttl"); !ok {
		t.Fatal("TTL 内读取应命中")
	}
	time.Sleep(1100 * time.Millisecond)
	if _, ok, _ := r.Get(ctx, "test:ttl"); ok {
		t.Fatal("TTL 过期后读取应未命中")
	}
}

// TestRedisNoExpiry 校验 ttl<=0 的键写入为持久键（无过期时间）
func TestRedisNoExpiry(t *testing.T) {
	r := newTestRedis(t)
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
	r := newTestRedis(t)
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
	r := newTestRedis(t)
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
