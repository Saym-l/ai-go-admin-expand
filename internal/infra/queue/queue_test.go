package queue

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
)

func unregisterForTest(t *testing.T, kinds ...string) {
	t.Helper()
	t.Cleanup(func() {
		registryMu.Lock()
		for _, k := range kinds {
			delete(registry, k)
		}
		registryMu.Unlock()
	})
}

func TestRegisterPanicsOnDuplicate(t *testing.T) {
	kind := "test:dup"
	unregisterForTest(t, kind)
	Register(kind, func(ctx context.Context, p struct{}) error { return nil })

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("重复注册未 panic")
		}
	}()
	Register(kind, func(ctx context.Context, p struct{}) error { return nil })
}

func TestRegisterPanicsOnEmptyKind(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("空白 kind 未 panic")
		}
	}()
	Register("   ", func(ctx context.Context, p struct{}) error { return nil })
}

func TestRegisterPanicsOnNilHandler(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("nil 处理器未 panic")
		}
	}()
	var handler Handler[struct{}]
	Register("test:nil-handler", handler)
}

func TestInvalidPayloadSkipsRetry(t *testing.T) {
	kind := "test:invalid-payload"
	unregisterForTest(t, kind)
	Register(kind, func(ctx context.Context, p echoPayload) error { return nil })

	registryMu.RLock()
	e := registry[kind]
	registryMu.RUnlock()
	err := e.handle(context.Background(), asynq.NewTask(kind, []byte("{bad-json")))
	if err == nil {
		t.Fatal("非法载荷应返回错误")
	}
	if !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("非法载荷错误应包装 asynq.SkipRetry: %v", err)
	}
}

func TestZeroJobRejectsEnqueue(t *testing.T) {
	var zero Job[echoPayload]
	if _, err := zero.Enqueue(context.Background(), echoPayload{}); err == nil {
		t.Fatal("零值 Job 调用 Enqueue 应报错")
	}
}

func TestStartWorkerFailsCleanlyOnBadRedis(t *testing.T) {
	svc := &Service{
		opt: asynq.RedisClientOpt{Addr: "127.0.0.1:1"},
	}
	if err := svc.StartWorker(); err == nil {
		svc.Shutdown()
		t.Fatal("连接不可达 Redis 时 StartWorker 应失败")
	}
	if svc.started || svc.server != nil {
		t.Fatal("StartWorker 失败后不应残留 started 状态或 server 实例")
	}
}

func TestCloseClientRejectsNewClient(t *testing.T) {
	mr := miniredis.RunT(t)
	svc := &Service{
		opt: asynq.RedisClientOpt{Addr: mr.Addr()},
	}
	svc.CloseClient()
	if _, err := svc.enqueueClient(); !errors.Is(err, ErrClientClosed) {
		t.Fatalf("CloseClient 后应返回 ErrClientClosed，实际 = %v", err)
	}
}

type echoPayload struct {
	Msg string `json:"msg"`
	N   int    `json:"n"`
}

// TestEndToEnd 在单一 worker 生命周期内验证完整链路：
// 入队 → 消费 → payload 正确传递；失败任务 MaxRetry(0) 不重试直接入 archive
func TestEndToEnd(t *testing.T) {
	mr := miniredis.RunT(t)

	unregisterForTest(t, "test:echo", "test:fail")
	received := make(chan echoPayload, 1)
	echoJob := Register("test:echo", func(ctx context.Context, p echoPayload) error {
		received <- p
		return nil
	})

	var attempts atomic.Int32
	failDone := make(chan struct{})
	failJob := Register("test:fail", func(ctx context.Context, p echoPayload) error {
		attempts.Add(1)
		select {
		case <-failDone:
		default:
			close(failDone)
		}
		return errors.New("模拟失败")
	})

	m := Manager()
	m.mu.Lock()
	origOpt := m.opt
	m.opt = asynq.RedisClientOpt{Addr: mr.Addr()}
	m.clientClosed = false
	m.mu.Unlock()
	t.Cleanup(func() {
		m.Shutdown()
		m.mu.Lock()
		m.opt = origOpt
		m.clientClosed = false
		m.mu.Unlock()
	})

	if err := m.StartWorker(); err != nil {
		t.Fatalf("启动 worker: %v", err)
	}

	// ---- 正路径：入队 → 消费 → payload 正确 ----
	info, err := echoJob.Enqueue(context.Background(), echoPayload{Msg: "hello", N: 42})
	if err != nil {
		t.Fatalf("入队: %v", err)
	}
	if info.Queue != "default" {
		t.Errorf("队列 = %q, 期望 default", info.Queue)
	}

	select {
	case p := <-received:
		if p.Msg != "hello" || p.N != 42 {
			t.Errorf("payload = %+v, 期望 {hello 42}", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("5 秒内未消费到任务")
	}

	// ---- 失败路径：MaxRetry(0) 不重试，进入 archive ----
	if _, err := failJob.Enqueue(context.Background(), echoPayload{}, asynq.MaxRetry(0)); err != nil {
		t.Fatalf("入队失败任务: %v", err)
	}

	select {
	case <-failDone:
	case <-time.After(5 * time.Second):
		t.Fatal("5 秒内失败任务未执行")
	}

	// 等待归档（归档与执行是异步的）
	time.Sleep(300 * time.Millisecond)
	if got := attempts.Load(); got != 1 {
		t.Errorf("执行次数 = %d, 期望 1（MaxRetry(0) 不应重试）", got)
	}

	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: mr.Addr()})
	defer inspector.Close()
	archived, err := inspector.ListArchivedTasks("default", asynq.PageSize(10))
	if err != nil {
		t.Fatalf("查询 archive: %v", err)
	}
	if len(archived) != 1 {
		t.Errorf("archive 任务数 = %d, 期望 1", len(archived))
	}
}
