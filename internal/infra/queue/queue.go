// Package queue 基于 asynq（Redis）的异步任务队列
//
// 职责划分：cron（task 包）管「什么时候跑」的调度，queue 管「异步重活」的执行；
// asynq 自带的 Scheduler 不启用，避免两套调度语义。
//
// 注意：asynq 部分 Lua 脚本不兼容 Redis Cluster，仅支持单机/Sentinel 部署形态。
package queue

import (
	"fmt"
	"log"
	"sync"

	"github.com/hibiken/asynq"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
)

// Service 队列服务，封装 asynq Client（入队）与 Server（消费）
type Service struct {
	// opt 非零值时覆盖配置中的 Redis 连接参数（测试注入用，同包内可写）
	opt        asynq.RedisClientOpt
	client     *asynq.Client
	clientOnce sync.Once

	server     *asynq.Server
	serverOnce sync.Once
	started    bool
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
	cfg := config.Get().Queue.Redis
	return asynq.RedisClientOpt{
		Addr:     fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
		PoolSize: cfg.PoolSize,
	}
}

// Client 返回入队客户端（懒初始化；asynq.Client 本身不立即建立连接，Enqueue 时才连接）
func (s *Service) Client() *asynq.Client {
	s.clientOnce.Do(func() {
		s.client = asynq.NewClient(s.connOpt())
	})
	return s.client
}

// StartWorker 启动消费者，按注册表挂载全部任务处理器
//
// 幂等；server.Start 阻塞，内部以 goroutine 运行。
// 多实例部署时各 worker 天然竞争消费（Redis Lua 原子出队），无需额外分布式锁。
func (s *Service) StartWorker() error {
	var startErr error
	s.serverOnce.Do(func() {
		cfg := config.Get().Queue.Worker
		queues := cfg.Queues
		if len(queues) == 0 {
			queues = map[string]int{"default": 1}
		}
		concurrency := cfg.Concurrency
		if concurrency <= 0 {
			concurrency = 10
		}

		s.server = asynq.NewServer(s.connOpt(), asynq.Config{
			Concurrency: concurrency,
			Queues:      queues,
		})

		mux := asynq.NewServeMux()
		n := 0
		registryMu.RLock()
		for kind, e := range registry {
			mux.HandleFunc(kind, e.handle)
			n++
		}
		registryMu.RUnlock()

		s.started = true
		go func() {
			log.Printf("[queue] worker 启动，并发 %d，队列 %v，已注册任务处理器 %d 个", concurrency, queues, n)
			if err := s.server.Run(mux); err != nil {
				log.Printf("[queue] worker 异常退出: %v", err)
			}
		}()
	})
	return startErr
}

// Shutdown 优雅停止 worker：不再取新任务，等待进行中任务完成后退出
func (s *Service) Shutdown() {
	if s.server != nil {
		s.server.Shutdown()
	}
	if s.client != nil {
		_ = s.client.Close()
	}
}
