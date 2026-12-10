package driver

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

func newTestRedis(t *testing.T) (*Redis, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	r := &Redis{client: redis.NewClient(&redis.Options{Addr: mr.Addr()})}
	return r, mr
}

func TestRedisCreateGetDelete(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	tk := &model.Token{
		Token:     "hash123",
		Type:      "admin_login",
		UserID:    1,
		CreatedAt: time.Now(),
		ExpiredAt: time.Now().Add(time.Hour),
	}
	if err := r.Create(ctx, tk); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := r.Get(ctx, "hash123")
	if err != nil || got == nil {
		t.Fatalf("Get: got=%v err=%v", got, err)
	}
	if got.UserID != 1 || got.Type != "admin_login" || got.Token != "hash123" {
		t.Errorf("字段不匹配（Token 按键回填）: %+v", got)
	}

	// 不存在返回 nil,nil
	if got, err := r.Get(ctx, "nonexist"); err != nil || got != nil {
		t.Errorf("不存在应返回 nil,nil: got=%v err=%v", got, err)
	}

	if err := r.Delete(ctx, "hash123"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, _ := r.Get(ctx, "hash123"); got != nil {
		t.Error("删除后仍可取到")
	}
}

func TestRedisCreateRejectsExpired(t *testing.T) {
	r, _ := newTestRedis(t)
	err := r.Create(context.Background(), &model.Token{
		Token: "x", Type: "admin_login", UserID: 1, ExpiredAt: time.Now().Add(-time.Hour),
	})
	if err == nil {
		t.Fatal("过期令牌应报错")
	}
}

func TestRedisTTLAutoExpire(t *testing.T) {
	r, mr := newTestRedis(t)
	ctx := context.Background()

	if err := r.Create(ctx, &model.Token{
		Token: "ttl1", Type: "admin_login", UserID: 1, ExpiredAt: time.Now().Add(100 * time.Millisecond),
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// miniredis 时间快进
	mr.FastForward(200 * time.Millisecond)
	if got, _ := r.Get(ctx, "ttl1"); got != nil {
		t.Error("TTL 到期后仍可取到")
	}
	// ClearExpired 为空操作且不报错
	if err := r.ClearExpired(ctx); err != nil {
		t.Errorf("ClearExpired: %v", err)
	}
}

func TestRedisClear(t *testing.T) {
	r, _ := newTestRedis(t)
	ctx := context.Background()

	for _, token := range []string{"t1", "t2"} {
		if err := r.Create(ctx, &model.Token{
			Token: token, Type: "admin_login", UserID: 7, ExpiredAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatalf("Create %s: %v", token, err)
		}
	}
	// 另一用户/类型的令牌不受影响
	if err := r.Create(ctx, &model.Token{
		Token: "other", Type: "admin_login", UserID: 8, ExpiredAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("Create other: %v", err)
	}

	if err := r.Clear(ctx, 7, "admin_login"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	for _, token := range []string{"t1", "t2"} {
		if got, _ := r.Get(ctx, token); got != nil {
			t.Errorf("%s 应被清除", token)
		}
	}
	if got, _ := r.Get(ctx, "other"); got == nil {
		t.Error("其他用户令牌不应受影响")
	}
}
