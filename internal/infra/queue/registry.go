package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/hibiken/asynq"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
)

// Handler 任务处理函数，payload 为入队时 JSON 序列化数据的反序列化结果
type Handler[T any] func(ctx context.Context, payload T) error

// Job 类型化任务句柄（Register 返回值），提供类型安全的入队能力
type Job[T any] struct {
	kind string
}

// Kind 返回任务类型名
func (j Job[T]) Kind() string {
	return j.kind
}

type entry struct {
	handle func(ctx context.Context, task *asynq.Task) error
}

var (
	registryMu sync.RWMutex
	registry   = map[string]entry{}
)

// Register 注册任务类型与处理函数，返回类型化入队句柄
//
// 重复注册同一 kind 直接 panic（编程错误尽早暴露，与 task.RegisterJob 一致）。
// 通常在 jobs 包中以包级变量接收返回值：
//
//	var MailSend = queue.Register("mail:send", mailSendHandler)
func Register[T any](kind string, handler Handler[T]) Job[T] {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		panic("queue: 任务类型名不能为空")
	}
	if handler == nil {
		panic(fmt.Sprintf("queue: 任务类型 %q 处理器不能为空", kind))
	}

	registryMu.Lock()
	defer registryMu.Unlock()
	if _, dup := registry[kind]; dup {
		panic(fmt.Sprintf("queue: 任务类型 %q 重复注册", kind))
	}

	registry[kind] = entry{
		handle: func(ctx context.Context, task *asynq.Task) error {
			var payload T
			if err := json.Unmarshal(task.Payload(), &payload); err != nil {
				// 载荷结构不合法重试也不会成功，直接入 archive
				return fmt.Errorf("queue: 反序列化任务 %q 载荷: %w", kind, errors.Join(err, asynq.SkipRetry))
			}
			return handler(ctx, payload)
		},
	}
	return Job[T]{kind: kind}
}

// Enqueue 入队任务，payload 将 JSON 序列化
//
// 默认应用 queue.retry 配置的重试次数；通过 opts 传入 asynq.MaxRetry 等可覆盖
// （asynq 选项按顺序应用，后者覆盖前者）。常用选项：
//
//	asynq.Queue("critical")   指定队列（默认 default）
//	asynq.MaxRetry(5)         重试次数
//	asynq.ProcessIn(time.Hour) 延迟入队
//	asynq.Unique(time.Hour)    唯一性去重
func (j Job[T]) Enqueue(ctx context.Context, payload T, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	if strings.TrimSpace(j.kind) == "" {
		return nil, fmt.Errorf("queue: 未初始化的任务句柄")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("queue: 序列化任务 %q 载荷: %w", j.kind, err)
	}

	client, err := Manager().enqueueClient()
	if err != nil {
		return nil, fmt.Errorf("queue: 入队任务 %q: %w", j.kind, err)
	}

	retry := 3
	if config.Initialized() {
		retry = config.Get().Queue.Retry
	}
	defaults := []asynq.Option{asynq.MaxRetry(retry)}
	info, err := client.EnqueueContext(ctx, asynq.NewTask(j.kind, data), append(defaults, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("queue: 入队任务 %q: %w", j.kind, err)
	}
	return info, nil
}
