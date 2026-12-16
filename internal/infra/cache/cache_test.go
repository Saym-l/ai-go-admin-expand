package cache

import (
	"context"
	"testing"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache/driver"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
)

// TestServiceKeyPrefix 校验 Service 读写时自动拼接 key 前缀
func TestServiceKeyPrefix(t *testing.T) {
	mem := driver.NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = mem.Close() })
	svc := NewService(mem, "test:")
	ctx := context.Background()

	if err := svc.Set(ctx, "k", []byte("v"), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}
	// 驱动层应以前缀键存储
	if _, ok, _ := mem.Get(ctx, "test:k"); !ok {
		t.Fatal("驱动层应以拼接前缀后的键存储")
	}
	if _, ok, _ := mem.Get(ctx, "k"); ok {
		t.Fatal("驱动层不应存在无前缀键")
	}
	// Service 层以前缀无关的业务键读写
	if val, ok, _ := svc.Get(ctx, "k"); !ok || string(val) != "v" {
		t.Fatalf("Service Get = (%q, %v), 期望 (v, true)", val, ok)
	}
}

// TestGenericRoundTrip 校验泛型包装的 JSON 序列化与反序列化
func TestGenericRoundTrip(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
	ctx := context.Background()

	type payload struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	want := payload{Name: "张三", Age: 18}

	if err := Set(ctx, "test:generic", want, time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, ok, err := Get[payload](ctx, "test:generic")
	if err != nil || !ok {
		t.Fatalf("Get = (%+v, %v, %v), 期望命中", got, ok, err)
	}
	if got != want {
		t.Fatalf("Get = %+v, 期望 %+v", got, want)
	}
}

// TestGenericGetMissing 校验泛型读取不存在键返回 ok=false 且无错误
func TestGenericGetMissing(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}

	_, ok, err := Get[string](context.Background(), "test:not-exists")
	if err != nil || ok {
		t.Fatalf("Get 不存在键 = (ok=%v, err=%v), 期望 (false, nil)", ok, err)
	}
}

// TestGenericGetDelete 校验泛型一次性消费语义
func TestGenericGetDelete(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
	ctx := context.Background()

	if err := Set(ctx, "test:once", "v", 0); err != nil {
		t.Fatalf("Set: %v", err)
	}
	val, ok, _ := GetDelete[string](ctx, "test:once")
	if !ok || val != "v" {
		t.Fatalf("首次 GetDelete = (%q, %v), 期望 (v, true)", val, ok)
	}
	if _, ok, _ := GetDelete[string](ctx, "test:once"); ok {
		t.Fatal("二次 GetDelete 应未命中")
	}
}

// TestGenericDelete 校验泛型包装的删除
func TestGenericDelete(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
	ctx := context.Background()

	_ = Set(ctx, "test:del", "v", 0)
	if err := Delete(ctx, "test:del"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok, _ := Get[string](ctx, "test:del"); ok {
		t.Fatal("删除后读取应未命中")
	}
}

// TestClosedDriverReturnsErrClosed 校验关闭后兜底驱动行为安全无泄漏
func TestClosedDriverReturnsErrClosed(t *testing.T) {
	svc := NewService(closedDriver{}, "test:")
	ctx := context.Background()
	if err := svc.Set(ctx, "k", []byte("v"), time.Second); err != ErrClosed {
		t.Fatalf("Set err = %v, 期望 ErrClosed", err)
	}
	if _, _, err := svc.Get(ctx, "k"); err != ErrClosed {
		t.Fatalf("Get err = %v, 期望 ErrClosed", err)
	}
	if err := svc.Clear(ctx); err != ErrClosed {
		t.Fatalf("Clear err = %v, 期望 ErrClosed", err)
	}
}

// TestServiceClear 校验 Clear 仅清理当前前缀下的键，不影响其他前缀
func TestServiceClear(t *testing.T) {
	mem := driver.NewMemory(time.Minute, 0)
	t.Cleanup(func() { _ = mem.Close() })
	svc := NewService(mem, "test:")
	other := NewService(mem, "other:")
	ctx := context.Background()

	_ = svc.Set(ctx, "a", []byte("1"), 0)
	_ = svc.Set(ctx, "b", []byte("2"), 0)
	_ = other.Set(ctx, "k", []byte("keep"), 0)

	if err := svc.Clear(ctx); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	for _, key := range []string{"a", "b"} {
		if _, ok, _ := svc.Get(ctx, key); ok {
			t.Fatalf("键 %q 应被清理", key)
		}
	}
	if val, ok, _ := other.Get(ctx, "k"); !ok || string(val) != "keep" {
		t.Fatalf("其他前缀键应保留: (%q, %v)", val, ok)
	}
	if _, ok, _ := mem.Get(ctx, "test:a"); ok {
		t.Fatal("驱动层不应残留已清理前缀的键")
	}
}
