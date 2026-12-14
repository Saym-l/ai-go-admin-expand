package driver

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

func newTestRedis(t *testing.T, prefix string) (*Redis, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	r := NewRedisWithClient(redis.NewClient(&redis.Options{Addr: mr.Addr()}), prefix)
	t.Cleanup(func() { _ = r.Close() })
	return r, mr
}

func TestRedisCreateGetDelete(t *testing.T) {
	r, _ := newTestRedis(t, "")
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
	// Delete 应顺手从 ZSet 索引移除已注销成员
	members, err := r.client.ZRange(ctx, r.idxKey(1, "admin_login"), 0, -1).Result()
	if err != nil {
		t.Fatalf("ZRange: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("Delete 后索引成员未清理: %v", members)
	}
}

func TestRedisCreateRejectsExpired(t *testing.T) {
	r, _ := newTestRedis(t, "")
	err := r.Create(context.Background(), &model.Token{
		Token: "x", Type: "admin_login", UserID: 1, ExpiredAt: time.Now().Add(-time.Hour),
	})
	if err == nil {
		t.Fatal("过期令牌应报错")
	}
}

func TestRedisTTLAutoExpire(t *testing.T) {
	r, mr := newTestRedis(t, "")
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

func TestRedisZSetPrunesExpiredMembersOnCreate(t *testing.T) {
	r, _ := newTestRedis(t, "")
	ctx := context.Background()

	// 先手动写入一条已过期成员（score 为过去时间戳）模拟历史残留
	idxKey := r.idxKey(9, "admin_login")
	pastScore := float64(time.Now().Add(-time.Minute).UnixMilli())
	if err := r.client.ZAdd(ctx, idxKey, redis.Z{Score: pastScore, Member: "stale_token"}).Err(); err != nil {
		t.Fatalf("seed ZAdd: %v", err)
	}

	// 新令牌写入应原子修剪已过期成员
	if err := r.Create(ctx, &model.Token{
		Token: "fresh_token", Type: "admin_login", UserID: 9, ExpiredAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	members, err := r.client.ZRange(ctx, idxKey, 0, -1).Result()
	if err != nil {
		t.Fatalf("ZRange: %v", err)
	}
	if len(members) != 1 || members[0] != "fresh_token" {
		t.Fatalf("ZSet 成员 = %v, 期望仅保留 [fresh_token]", members)
	}
}

func TestRedisUpgradeFromLegacySet(t *testing.T) {
	r, _ := newTestRedis(t, "")
	ctx := context.Background()

	// 场景 1：旧版本 Set 索引存在时，Clear 应兼容清理而不报 WRONGTYPE
	legacyIdx := r.idxKey(3, "admin_login")
	_ = r.client.Set(ctx, r.key("old1"), `{"user_id":3,"type":"admin_login"}`, time.Hour).Err()
	_ = r.client.SAdd(ctx, legacyIdx, "old1").Err()

	if err := r.Clear(ctx, 3, "admin_login"); err != nil {
		t.Fatalf("Clear 旧 Set 索引失败: %v", err)
	}
	if got, _ := r.Get(ctx, "old1"); got != nil {
		t.Fatal("旧令牌应被 Clear 清除")
	}

	// 场景 2：旧 Set 索引存在时，Create 应平滑重建为 ZSet 而不报 WRONGTYPE
	legacyIdx2 := r.idxKey(4, "admin_login")
	_ = r.client.SAdd(ctx, legacyIdx2, "legacy_member").Err()
	if err := r.Create(ctx, &model.Token{
		Token: "new1", Type: "admin_login", UserID: 4, ExpiredAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("Create 遇到旧 Set 索引时应平滑升级: %v", err)
	}
	if typ, _ := r.client.Type(ctx, legacyIdx2).Result(); typ != "zset" {
		t.Fatalf("升级后索引类型 = %q, 期望 zset", typ)
	}
}

func TestRedisCustomPrefixIsolation(t *testing.T) {
	mr := miniredis.RunT(t)
	r1 := NewRedisWithClient(redis.NewClient(&redis.Options{Addr: mr.Addr()}), "sys1:token:")
	r2 := NewRedisWithClient(redis.NewClient(&redis.Options{Addr: mr.Addr()}), "sys2:token:")
	t.Cleanup(func() {
		_ = r1.Close()
		_ = r2.Close()
	})
	ctx := context.Background()

	_ = r1.Create(ctx, &model.Token{Token: "same", Type: "admin_login", UserID: 1, ExpiredAt: time.Now().Add(time.Hour)})
	_ = r2.Create(ctx, &model.Token{Token: "same", Type: "admin_login", UserID: 1, ExpiredAt: time.Now().Add(time.Hour)})

	if err := r1.Clear(ctx, 1, "admin_login"); err != nil {
		t.Fatalf("r1.Clear: %v", err)
	}
	if got, _ := r1.Get(ctx, "same"); got != nil {
		t.Fatal("sys1 令牌应被清除")
	}
	if got, _ := r2.Get(ctx, "same"); got == nil {
		t.Fatal("sys2 令牌不应受 sys1 影响")
	}
}

func TestRedisClear(t *testing.T) {
	r, _ := newTestRedis(t, "")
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

func TestRedisListByUser(t *testing.T) {
	r, mr := newTestRedis(t, "")
	ctx := context.Background()

	// 空索引返回空列表
	if list, err := r.ListByUser(ctx, 1, "admin_login"); err != nil || len(list) != 0 {
		t.Fatalf("空索引应返回空列表: len=%d err=%v", len(list), err)
	}

	// 写入三个令牌（含元数据），一个属于其他用户，一个已过期
	base := time.Now()
	mk := func(hash string, uid uint, ip, ua string, created, expired time.Time) {
		if err := r.Create(ctx, &model.Token{
			Token: hash, Type: "admin_login", UserID: uid,
			IP: ip, UserAgent: ua,
			CreatedAt: created, ExpiredAt: expired,
		}); err != nil {
			t.Fatalf("Create %s: %v", hash, err)
		}
	}
	mk("hash-old", 1, "1.1.1.1", "curl/7", base.Add(-2*time.Hour), base.Add(2*time.Hour))
	mk("hash-new", 1, "2.2.2.2", "curl/8", base.Add(-time.Hour), base.Add(3*time.Hour))
	mk("hash-other", 2, "3.3.3.3", "curl/9", base.Add(-time.Hour), base.Add(3*time.Hour))

	list, err := r.ListByUser(ctx, 1, "admin_login")
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应返回 2 个令牌: %d", len(list))
	}
	// 按创建时间倒序：hash-new 在前
	if list[0].Token != "hash-new" || list[1].Token != "hash-old" {
		t.Fatalf("排序错误: %s, %s", list[0].Token, list[1].Token)
	}
	// 元数据完整回填
	if list[0].IP != "2.2.2.2" || list[0].UserAgent != "curl/8" {
		t.Fatalf("元数据缺失: %+v", list[0])
	}

	// 过期成员本体被 TTL 淘汰后应自动过滤并清理索引残留
	if err := r.Create(ctx, &model.Token{
		Token: "hash-short", Type: "admin_login", UserID: 1,
		CreatedAt: base, ExpiredAt: base.Add(time.Second),
	}); err != nil {
		t.Fatalf("Create hash-short: %v", err)
	}
	mr.FastForward(2 * time.Second)

	list, err = r.ListByUser(ctx, 1, "admin_login")
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	for _, tk := range list {
		if tk.Token == "hash-short" {
			t.Fatal("已过期本体不应出现在列表中")
		}
	}
	members, err := r.client.ZRange(ctx, r.idxKey(1, "admin_login"), 0, -1).Result()
	if err != nil {
		t.Fatalf("ZRange: %v", err)
	}
	for _, m := range members {
		if m == "hash-short" {
			t.Fatal("索引残留成员未被清理")
		}
	}
}

func TestRedisListAll(t *testing.T) {
	r, mr := newTestRedis(t, "")
	ctx := context.Background()

	// 空索引返回空列表
	if list, err := r.ListAll(ctx, "admin_login"); err != nil || len(list) != 0 {
		t.Fatalf("空索引应返回空列表: len=%d err=%v", len(list), err)
	}

	// 两个用户各两个令牌，另一类型的令牌不应混入；按创建时间倒序
	base := time.Now()
	mk := func(hash string, uid uint, tokenType string, created, expired time.Time) {
		if err := r.Create(ctx, &model.Token{
			Token: hash, Type: tokenType, UserID: uid,
			CreatedAt: created, ExpiredAt: expired,
		}); err != nil {
			t.Fatalf("Create %s: %v", hash, err)
		}
	}
	mk("hash-u1-old", 1, "admin_login", base.Add(-3*time.Hour), base.Add(2*time.Hour))
	mk("hash-u2-new", 2, "admin_login", base.Add(-time.Hour), base.Add(2*time.Hour))
	mk("hash-u1-new", 1, "admin_login", base.Add(-2*time.Hour), base.Add(2*time.Hour))
	mk("hash-other-type", 1, "other_type", base, base.Add(2*time.Hour))

	list, err := r.ListAll(ctx, "admin_login")
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("应返回 3 个令牌: %d", len(list))
	}
	// 按创建时间倒序：u2-new > u1-new > u1-old
	want := []string{"hash-u2-new", "hash-u1-new", "hash-u1-old"}
	for i, tk := range list {
		if tk.Token != want[i] {
			t.Fatalf("排序错误: 期望 %v 实际 [%s %s %s]", want, list[0].Token, list[1].Token, list[2].Token)
		}
	}

	// 某用户索引中的过期本体残留应被过滤并清理
	if err := r.Create(ctx, &model.Token{
		Token: "hash-short", Type: "admin_login", UserID: 2,
		CreatedAt: base, ExpiredAt: base.Add(time.Second),
	}); err != nil {
		t.Fatalf("Create hash-short: %v", err)
	}
	mr.FastForward(2 * time.Second)

	list, err = r.ListAll(ctx, "admin_login")
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("过期残留应被过滤: len=%d", len(list))
	}
	members, err := r.client.ZRange(ctx, r.idxKey(2, "admin_login"), 0, -1).Result()
	if err != nil {
		t.Fatalf("ZRange: %v", err)
	}
	for _, m := range members {
		if m == "hash-short" {
			t.Fatal("索引残留成员未被清理")
		}
	}
}
