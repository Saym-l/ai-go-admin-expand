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
	"strings"
	"sync"

	"github.com/hibiken/asynq"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/redisx"
)

// Service 队列服务，封装 asynq Client（入队）与 Server（消费）
type Service struct {
	// opt 非零值时覆盖配置中的 Redis 连接参数（测试注入用，同包内可写）
	opt asynq.RedisClientOpt

	mu      sync.Mutex
	client  *asynq.Client
	server  *asynq.Server
	started bool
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		s.client = asynq.NewClient(s.connOpt())
	}
	return s.client
}

// StartWorker 启动消费者，按注册表挂载全部任务处理器
//
// 幂等；asynq.Server.Start 本身非阻塞。退出信号由应用层统一处理，
// 这里不使用 asynq.Server.Run，避免其私自监听并截获进程信号。
// 多实例部署时各 worker 天然竞争消费（Redis Lua 原子出队），无需额外分布式锁。
func (s *Service) StartWorker() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return nil
	}

	// 测试可经 opt 注入连接参数；只有使用配置连接时才校验配置值
	if s.opt.Addr == "" {
		redisCfg := config.Get().Queue.Redis
		if strings.TrimSpace(redisCfg.Host) == "" || redisCfg.Port < 1 || redisCfg.Port > 65535 {
			return fmt.Errorf("队列 Redis 连接配置无效: host=%q port=%d", redisCfg.Host, redisCfg.Port)
		}
	}

	cfg := config.Get().Queue.Worker
	queues := cfg.Queues
	if len(queues) == 0 {
		queues = map[string]int{"default": 1}
	}
	concurrency := cfg.Concurrency
	if concurrency <= 0 {
		concurrency = 10
	}

	server := asynq.NewServer(s.connOpt(), asynq.Config{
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

	// 队列启用时 Redis 是必需组件；启动阶段 fail-fast，避免 worker 空转且只能在后台健康检查日志中发现
	if err := server.Ping(); err != nil {
		return fmt.Errorf("连接队列 Redis: %w", err)
	}
	if err := server.Start(mux); err != nil {
		return fmt.Errorf("启动 asynq worker: %w", err)
	}

	s.server = server
	s.started = true
	log.Printf("[queue] worker 启动，并发 %d，队列 %v，已注册任务处理器 %d 个", concurrency, queues, n)
	return nil
}

// StopWorker 优雅停止 worker：不再取新任务，等待进行中任务完成后退出
func (s *Service) StopWorker() {
	s.mu.Lock()
	server := s.server
	s.server = nil
	s.started = false
	s.mu.Unlock()

	if server != nil {
		server.Shutdown()
	}
}

// CloseClient 关闭入队客户端连接
func (s *Service) CloseClient() {
	s.mu.Lock()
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
