// Package queue 基于 asynq（Redis）的异步任务队列
//
// 职责划分：cron（task 包）管「什么时候跑」的调度，queue 管「异步重活」的执行；
// asynq 自带的 Scheduler 不启用，避免两套调度语义。
//
// 注意：asynq 部分 Lua 脚本不兼容 Redis Cluster，仅支持单机/Sentinel 部署形态。
package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/redisx"
)

var (
	// ErrClientClosed 入队客户端已关闭
	ErrClientClosed = errors.New("queue: 入队客户端已关闭")
	// ErrWorkerStopping worker 正在停止中
	ErrWorkerStopping = errors.New("queue: worker 正在停止中")
)

// Service 队列服务，封装 asynq Client（入队）与 Server（消费）
type Service struct {
	// opt 非零值时覆盖配置中的 Redis 连接参数（测试注入用，同包内可写）
	opt asynq.RedisClientOpt

	mu           sync.Mutex
	client       *asynq.Client
	clientClosed bool
	server       *asynq.Server
	started      bool
	stopping     bool
	stopDone     chan struct{}
}

// connOpt 返回生效的 Redis 连接参数
func (s *Service) connOpt() asynq.RedisClientOpt {
	if s.opt.Addr != "" {
		return s.opt
	}
	return RedisConnOpt()
}

var (
	once     sync.Once
	instance *Service
)

// Manager 返回全局队列实例
func Manager() *Service {
	once.Do(func() {
		instance = &Service{}
	})
	return instance
}

// RedisConnOpt 根据配置构建 asynq Redis 连接参数
func RedisConnOpt() asynq.RedisClientOpt {
	if !config.Initialized() {
		panic("queue: 配置尚未初始化")
	}
	cfg := config.Get().Queue.Redis
	return asynq.RedisClientOpt{
		Addr:      redisx.Addr(cfg.Host, cfg.Port),
		Username:  cfg.Username,
		Password:  cfg.Password,
		DB:        cfg.DB,
		PoolSize:  cfg.PoolSize,
		TLSConfig: redisx.TLSConfig(cfg.Host, cfg.TLSEnabled),
	}
}

// Client 返回入队客户端（懒初始化；asynq.Client 本身不立即建立连接，Enqueue 时才连接）
func (s *Service) Client() *asynq.Client {
	c, _ := s.enqueueClient()
	return c
}

// enqueueClient 获取入队客户端，服务已关闭时返回 ErrClientClosed，避免停机后重建泄漏
func (s *Service) enqueueClient() (*asynq.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clientClosed {
		return nil, ErrClientClosed
	}
	if s.client == nil {
		s.client = asynq.NewClient(s.connOpt())
	}
	return s.client, nil
}

// pingRedis 在锁外使用短超时探测 Redis 连通性并立即关闭临时连接，避免持锁 I/O 或泄漏 Server 连接池
func pingRedis(opt asynq.RedisClientOpt) error {
	raw := opt.MakeRedisClient()
	rc, ok := raw.(redis.UniversalClient)
	if !ok {
		return nil
	}
	defer rc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return rc.Ping(ctx).Err()
}

// StartWorker 启动消费者，按注册表挂载全部任务处理器
//
// 幂等；asynq.Server.Start 本身非阻塞。退出信号由应用层统一处理，
// 这里不使用 asynq.Server.Run，避免其私自监听并截获进程信号。
// 多实例部署时各 worker 天然竞争消费（Redis Lua 原子出队），无需额外分布式锁。
func (s *Service) StartWorker() error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	if s.stopping {
		s.mu.Unlock()
		return ErrWorkerStopping
	}
	customOpt := s.opt.Addr != ""
	var opt asynq.RedisClientOpt
	if customOpt {
		opt = s.opt
	}
	s.mu.Unlock()

	// 测试可经 opt 注入连接参数；使用配置连接时做完整配置校验
	if !customOpt {
		if !config.Initialized() {
			return fmt.Errorf("queue: 配置尚未初始化")
		}
		redisCfg := config.Get().Queue.Redis
		if strings.TrimSpace(redisCfg.Host) == "" || redisCfg.Port < 1 || redisCfg.Port > 65535 || redisCfg.DB < 0 || redisCfg.PoolSize < 0 {
			return fmt.Errorf("队列 Redis 连接配置无效: host=%q port=%d db=%d pool_size=%d",
				redisCfg.Host, redisCfg.Port, redisCfg.DB, redisCfg.PoolSize)
		}
		opt = RedisConnOpt()
	}

	// 锁外执行短超时连通性检测，失败不泄漏 asynq.Server 连接池
	if err := pingRedis(opt); err != nil {
		return fmt.Errorf("连接队列 Redis: %w", err)
	}

	var workerCfg config.QueueWorkerConfig
	if config.Initialized() {
		workerCfg = config.Get().Queue.Worker
	}
	queues := maps.Clone(workerCfg.Queues)
	if len(queues) == 0 {
		queues = map[string]int{"default": 1}
	}
	concurrency := workerCfg.Concurrency
	if concurrency <= 0 {
		concurrency = 10
	}
	shutdownTimeout := time.Duration(workerCfg.ShutdownTimeout) * time.Second
	if shutdownTimeout <= 0 {
		shutdownTimeout = 10 * time.Second
	}
	if opt.PoolSize > 0 && opt.PoolSize < concurrency {
		slog.Warn("queue.redis.pool_size 小于 worker.concurrency，高并发下可能出现连接池争用",
			"component", "queue", "pool_size", opt.PoolSize, "concurrency", concurrency)
	}

	server := asynq.NewServer(opt, asynq.Config{
		Concurrency:     concurrency,
		Queues:          queues,
		ShutdownTimeout: shutdownTimeout,
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
			retried, _ := asynq.GetRetryCount(ctx)
			maxRetry, _ := asynq.GetMaxRetry(ctx)
			taskID, _ := asynq.GetTaskID(ctx)
			qname, _ := asynq.GetQueueName(ctx)
			slog.Error("队列任务执行失败",
				"component", "queue", "task_id", taskID, "type", task.Type(), "queue", qname,
				"retry", fmt.Sprintf("%d/%d", retried, maxRetry), "error", err)
		}),
	})

	mux := asynq.NewServeMux()
	n := 0
	registryMu.RLock()
	for kind, e := range registry {
		mux.HandleFunc(kind, e.handle)
		n++
	}
	registryMu.RUnlock()

	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		server.Shutdown()
		return nil
	}
	if s.stopping {
		s.mu.Unlock()
		server.Shutdown()
		return ErrWorkerStopping
	}
	if err := server.Start(mux); err != nil {
		s.mu.Unlock()
		server.Shutdown()
		return fmt.Errorf("启动 asynq worker: %w", err)
	}
	s.server = server
	s.started = true
	s.mu.Unlock()

	slog.Info("队列 worker 启动",
		"component", "queue", "concurrency", concurrency, "queues", queues,
		"shutdown_timeout", shutdownTimeout.String(), "handlers", n)
	return nil
}

// StopWorker 优雅停止 worker：不再取新任务，等待进行中任务完成后退出；
// 多个并发调用方共同等待本次停机彻底完成
func (s *Service) StopWorker() {
	s.mu.Lock()
	if s.stopping && s.stopDone != nil {
		done := s.stopDone
		s.mu.Unlock()
		<-done
		return
	}
	server := s.server
	if server == nil {
		s.started = false
		s.mu.Unlock()
		return
	}
	s.server = nil
	s.started = false
	s.stopping = true
	done := make(chan struct{})
	s.stopDone = done
	s.mu.Unlock()

	server.Shutdown()

	s.mu.Lock()
	s.stopping = false
	close(done)
	s.mu.Unlock()
}

// CloseClient 关闭入队客户端连接，并阻止后续重新创建连接池
func (s *Service) CloseClient() {
	s.mu.Lock()
	s.clientClosed = true
	client := s.client
	s.client = nil
	s.mu.Unlock()

	if client != nil {
		_ = client.Close()
	}
}

// Shutdown 完整关闭队列服务：先优雅停止 worker，再关闭入队客户端
func (s *Service) Shutdown() {
	s.StopWorker()
	s.CloseClient()
}
