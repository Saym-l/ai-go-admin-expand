package captcha

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
)

// setup 初始化配置（内嵌配置随测试二进制编译，memory 缓存驱动无外部依赖）
func setup(t *testing.T) {
	t.Helper()
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
}

// createAndSolve 创建验证码并按缓存中的坐标构造正确点击序列
func createAndSolve(t *testing.T) Request {
	t.Helper()
	ctx := context.Background()

	result, err := Create(ctx)
	if err != nil {
		t.Fatalf("创建验证码: %v", err)
	}

	// 从缓存读回坐标信息，模拟用户按序点击正确元素中心
	record, ok, err := cache.Get[storedRecord](ctx, "captcha:"+result.Key)
	if err != nil || !ok {
		t.Fatalf("缓存中应能读回验证码记录: ok=%v err=%v", ok, err)
	}
	var info storedInfo
	if err := json.Unmarshal([]byte(record.Info), &info); err != nil {
		t.Fatalf("解析坐标: %v", err)
	}

	clicks := make([]ClickPoint, 0, len(result.Elements))
	for _, value := range result.Elements {
		ei := findElement(info.Elements, value)
		if ei == nil {
			t.Fatalf("未找到元素 %s 的坐标信息", value)
		}
		clicks = append(clicks, ClickPoint{X: ei.X, Y: ei.Y, Element: value})
	}
	return Request{Key: result.Key, Clicks: clicks, Width: result.Width, Height: result.Height}
}

// TestCreateAndCheckSuccess 校验正确点击时预验与消费验均通过，且消费后验证码失效
func TestCreateAndCheckSuccess(t *testing.T) {
	setup(t)
	ctx := context.Background()

	req := createAndSolve(t)

	// 预验（deleteOnSuccess=false）：成功后验证码仍有效
	ok, err := Check(ctx, req, false)
	if err != nil || !ok {
		t.Fatalf("预验应通过: ok=%v err=%v", ok, err)
	}

	// 消费验（deleteOnSuccess=true）：成功后验证码失效
	ok, err = Check(ctx, req, true)
	if err != nil || !ok {
		t.Fatalf("消费验应通过: ok=%v err=%v", ok, err)
	}
	if ok, _ = Check(ctx, req, true); ok {
		t.Fatal("消费后再次校验应失败")
	}
}

// TestCheckWrongElement 校验错误元素点击验证失败，且预验失败后验证码作废
func TestCheckWrongElement(t *testing.T) {
	setup(t)
	ctx := context.Background()

	result, err := Create(ctx)
	if err != nil {
		t.Fatalf("创建验证码: %v", err)
	}

	req := Request{
		Key:    result.Key,
		Clicks: []ClickPoint{{X: 1, Y: 1, Element: "<必定不存在的元素>"}},
		Width:  result.Width,
		Height: result.Height,
	}
	if ok, _ := Check(ctx, req, false); ok {
		t.Fatal("错误元素预验应失败")
	}
	if ok, err := Check(ctx, req, false); ok || err == nil || err.Error() != "验证码不存在或已过期" {
		t.Fatalf("预验失败后验证码应作废: ok=%v err=%v", ok, err)
	}
}

// TestCheckNotFound 校验不存在的 key 校验失败
func TestCheckNotFound(t *testing.T) {
	setup(t)

	req := Request{Key: "not-exists", Width: 350, Height: 200}
	if ok, err := Check(context.Background(), req, true); ok || err == nil {
		t.Fatalf("不存在的 key 应校验失败: ok=%v err=%v", ok, err)
	}
}

// TestCreateConcurrentRace 验证并发生成点选验证码无字体绘制数据竞争（需配合 -race 运行）
func TestCreateConcurrentRace(t *testing.T) {
	setup(t)

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := Create(context.Background())
			if err != nil {
				errs <- err
				return
			}
			if res.Key == "" || res.Base64 == "" {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("并发 Create 失败: %v", err)
		}
	}
}

// TestCheckRejectsEmptyKey 校验空白 key 被前置拦截，不穿透缓存查询
func TestCheckRejectsEmptyKey(t *testing.T) {
	ok, err := Check(context.Background(), Request{Key: "   "}, true)
	if ok || err == nil {
		t.Fatalf("空 key 应被直接拒绝: ok=%v err=%v", ok, err)
	}
}
