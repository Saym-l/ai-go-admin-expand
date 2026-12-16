package driver

import (
	"context"
	"sync"
	"testing"
	"time"
)

// TestMemorySetGet 校验基本的写入与读取
func TestMemorySetGet(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	if err := m.Set(ctx, "k1", []byte("v1"), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}
	val, ok, err := m.Get(ctx, "k1")
	if err != nil || !ok {
		t.Fatalf("Get = (%q, %v, %v), 期望 (v1, true, nil)", val, ok, err)
	}
	if string(val) != "v1" {
		t.Fatalf("Get = %q, 期望 v1", val)
	}
}

// TestMemoryGetMissing 校验读取不存在的键返回 ok=false 且无错误
func TestMemoryGetMissing(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })

	val, ok, err := m.Get(context.Background(), "not-exists")
	if err != nil || ok || val != nil {
		t.Fatalf("Get 不存在键 = (%q, %v, %v), 期望 (nil, false, nil)", val, ok, err)
	}
}

// TestMemoryTTLExpire 校验带 TTL 的键到期后不可读
func TestMemoryTTLExpire(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "ttl-key", []byte("v"), 30*time.Millisecond)
	if _, ok, _ := m.Get(ctx, "ttl-key"); !ok {
		t.Fatal("TTL 内读取应命中")
	}
	time.Sleep(50 * time.Millisecond)
	if _, ok, _ := m.Get(ctx, "ttl-key"); ok {
		t.Fatal("TTL 过期后读取应未命中")
	}
}

// TestMemoryNoExpiry 校验 ttl<=0 的键永不过期
func TestMemoryNoExpiry(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "forever", []byte("v"), 0)
	_ = m.Set(ctx, "forever-negative", []byte("v"), -time.Second)
	time.Sleep(30 * time.Millisecond)
	for _, key := range []string{"forever", "forever-negative"} {
		if _, ok, _ := m.Get(ctx, key); !ok {
			t.Fatalf("键 %q 应永不过期", key)
		}
	}
}

// TestMemoryOverwrite 校验重复写入覆盖旧值与旧 TTL
func TestMemoryOverwrite(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "k", []byte("old"), 20*time.Millisecond)
	_ = m.Set(ctx, "k", []byte("new"), 0)
	val, ok, _ := m.Get(ctx, "k")
	if !ok || string(val) != "new" {
		t.Fatalf("覆盖后 Get = (%q, %v), 期望 (new, true)", val, ok)
	}
	time.Sleep(40 * time.Millisecond)
	if _, ok, _ := m.Get(ctx, "k"); !ok {
		t.Fatal("覆盖为永不过期后，原 TTL 不应再生效")
	}
}

// TestMemoryDelete 校验删除后不可读，删除不存在键不报错
func TestMemoryDelete(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "k", []byte("v"), 0)
	if err := m.Delete(ctx, "k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok, _ := m.Get(ctx, "k"); ok {
		t.Fatal("删除后读取应未命中")
	}
	if err := m.Delete(ctx, "not-exists"); err != nil {
		t.Fatalf("删除不存在键应无错误: %v", err)
	}
}

// TestMemoryGetDelete 校验一次性消费语义：首读命中且键被删除，后续读取未命中
func TestMemoryGetDelete(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "once", []byte("v"), 0)
	val, ok, _ := m.GetDelete(ctx, "once")
	if !ok || string(val) != "v" {
		t.Fatalf("首次 GetDelete = (%q, %v), 期望 (v, true)", val, ok)
	}
	if _, ok, _ := m.GetDelete(ctx, "once"); ok {
		t.Fatal("二次 GetDelete 应未命中")
	}
	if _, ok, _ := m.Get(ctx, "once"); ok {
		t.Fatal("GetDelete 后 Get 应未命中")
	}
}

// TestMemoryGetDeleteExpired 校验已过期的键即使未被清理，消费时也不命中
func TestMemoryGetDeleteExpired(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "expired", []byte("v"), 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if _, ok, _ := m.GetDelete(ctx, "expired"); ok {
		t.Fatal("过期键 GetDelete 应未命中")
	}
}

// TestMemoryConcurrentConsume 校验并发消费同一键时只有一路命中
func TestMemoryConcurrentConsume(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "race", []byte("v"), 0)
	const n = 50
	var wg sync.WaitGroup
	hits := make(chan struct{}, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok, _ := m.GetDelete(ctx, "race"); ok {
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

// TestMemoryConcurrentReadWrite 校验并发读写无数据竞争（需配合 -race 运行）
func TestMemoryConcurrentReadWrite(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = m.Set(ctx, "shared", []byte{byte(i)}, time.Second)
		}()
		go func() {
			defer wg.Done()
			_, _, _ = m.Get(ctx, "shared")
		}()
	}
	wg.Wait()
}

// TestMemoryValueIsolation 校验写入后修改原切片不影响缓存内的值
func TestMemoryValueIsolation(t *testing.T) {
	m := NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	src := []byte("abc")
	_ = m.Set(ctx, "iso", src, 0)
	src[0] = 'X'
	val, ok, _ := m.Get(ctx, "iso")
	if !ok || string(val) != "abc" {
		t.Fatalf("缓存值 = %q, 期望 abc（不受原切片修改影响）", val)
	}
}

// TestMemoryLRUEviction 校验超过容量后按最近最少使用顺序淘汰
func TestMemoryLRUEviction(t *testing.T) {
	m := NewMemory(time.Minute, 2)
	defer m.Close()
	ctx := context.Background()

	_ = m.Set(ctx, "a", []byte("1"), 0)
	_ = m.Set(ctx, "b", []byte("2"), 0)
	// 访问 a 后 b 成为最久未使用项
	if _, ok, _ := m.Get(ctx, "a"); !ok {
		t.Fatal("a 应命中")
	}
	_ = m.Set(ctx, "c", []byte("3"), 0)

	if _, ok, _ := m.Get(ctx, "b"); ok {
		t.Fatal("b 应被 LRU 淘汰")
	}
	for _, key := range []string{"a", "c"} {
		if _, ok, _ := m.Get(ctx, key); !ok {
			t.Fatalf("键 %q 应保留", key)
		}
	}
}

// TestMemoryOverwriteDoesNotDuplicateEntry 校验覆盖写入不会额外占用容量
func TestMemoryOverwriteDoesNotDuplicateEntry(t *testing.T) {
	m := NewMemory(time.Minute, 2)
	defer m.Close()
	ctx := context.Background()

	_ = m.Set(ctx, "a", []byte("1"), 0)
	_ = m.Set(ctx, "a", []byte("2"), 0)
	_ = m.Set(ctx, "b", []byte("3"), 0)

	if len(m.items) != 2 {
		t.Fatalf("条目数 = %d, 期望 2", len(m.items))
	}
	if val, ok, _ := m.Get(ctx, "a"); !ok || string(val) != "2" {
		t.Fatalf("覆盖后 Get = (%q, %v), 期望 (2, true)", val, ok)
	}
}

// TestMemoryCloseIdempotent 校验 Close 幂等
func TestMemoryCloseIdempotent(t *testing.T) {
	m := NewMemory(time.Millisecond, 1)
	if err := m.Close(); err != nil {
		t.Fatalf("首次 Close: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("二次 Close: %v", err)
	}
}

// TestMemoryEvictExpiredBeforeLive 校验超容淘汰时优先清理已过期僵尸键，不误淘汰有效热数据
func TestMemoryEvictExpiredBeforeLive(t *testing.T) {
	m := NewMemory(time.Hour, 2)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "live", []byte("keep"), 0)
	_ = m.Set(ctx, "expired", []byte("gone"), 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)

	// 写入新键触发超容（此时 expired 位于链表头部但已过期，live 位于尾部仍有效）
	_ = m.Set(ctx, "fresh", []byte("new"), 0)

	if val, ok, _ := m.Get(ctx, "live"); !ok || string(val) != "keep" {
		t.Fatalf("有效键 live 不应被过期僵尸键挤出: (%q, %v)", val, ok)
	}
	if val, ok, _ := m.Get(ctx, "fresh"); !ok || string(val) != "new" {
		t.Fatalf("新键 fresh 应存在: (%q, %v)", val, ok)
	}
}

// TestMemoryClearByPrefix 校验按前缀清理且不影响其他键，并正确维护条目计数
func TestMemoryClearByPrefix(t *testing.T) {
	m := NewMemory(time.Hour, 0)
	t.Cleanup(func() { _ = m.Close() })
	ctx := context.Background()

	_ = m.Set(ctx, "a:1", []byte("1"), 0)
	_ = m.Set(ctx, "a:2", []byte("2"), 0)
	_ = m.Set(ctx, "b:1", []byte("3"), 0)

	if err := m.Clear(ctx, "a:"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, ok, _ := m.Get(ctx, "a:1"); ok {
		t.Fatal("a:1 应被清理")
	}
	if _, ok, _ := m.Get(ctx, "a:2"); ok {
		t.Fatal("a:2 应被清理")
	}
	if val, ok, _ := m.Get(ctx, "b:1"); !ok || string(val) != "3" {
		t.Fatalf("b:1 应保留: (%q, %v)", val, ok)
	}
	if len(m.items) != 1 {
		t.Fatalf("条目数 = %d, 期望 1", len(m.items))
	}

	// 空前缀清空全部键
	if err := m.Clear(ctx, ""); err != nil {
		t.Fatalf("Clear 全部: %v", err)
	}
	if len(m.items) != 0 {
		t.Fatalf("条目数 = %d, 期望 0", len(m.items))
	}
}
