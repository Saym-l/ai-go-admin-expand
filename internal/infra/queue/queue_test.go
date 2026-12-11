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

func TestRegisterPanicsOnDuplicate(t *testing.T) {
	kind := "test:dup"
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
			t.Fatal("空 kind 未 panic")
		}
	}()
	Register("", func(ctx context.Context, p struct{}) error { return nil })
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

type echoPayload struct {
	Msg string `json:"msg"`
	N   int    `json:"n"`
}

// TestEndToEnd 在单一 worker 生命周期内验证完整链路：
// 入队 → 消费 → payload 正确传递；失败任务 MaxRetry(0) 不重试直接入 archive
func TestEndToEnd(t *testing.T) {
	mr := miniredis.RunT(t)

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
	m.opt = asynq.RedisClientOpt{Addr: mr.Addr()}

	if err := m.StartWorker(); err != nil {
		t.Fatalf("启动 worker: %v", err)
	}
	defer m.Shutdown()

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
