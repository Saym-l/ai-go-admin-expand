package serve

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	_ "github.com/ai-go-hub/ai-go-admin/internal/infra/queue/jobs" // 空白导入注册队列任务处理器
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/router"
	"github.com/ai-go-hub/ai-go-admin/internal/task"
	_ "github.com/ai-go-hub/ai-go-admin/internal/task/jobs" // 空白导入注册内置任务处理器

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

// NewCommand 返回启动 API 服务的 serve 命令
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:           "serve",
		Short:         "启动 API 服务",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          Run,
	}
}

// Run 启动 API 服务
func Run(cmd *cobra.Command, args []string) error {
	// 初始化文件配置系统
	if err := config.Init(); err != nil {
		return fmt.Errorf("初始化配置: %w", err)
	}

	// 设置全局时区
	loc, err := time.LoadLocation(config.Get().App.Timezone)
	if err != nil {
		return fmt.Errorf("加载时区: %w", err)
	}
	time.Local = loc

	// 初始化数据库连接
	if err := database.Init(); err != nil {
		return fmt.Errorf("初始化数据库: %w", err)
	}

	// 启动定时任务调度器
	if err := task.Manager().Start(); err != nil {
		return fmt.Errorf("启动定时任务调度器: %w", err)
	}

	// 内嵌启动队列消费者（独立 worker 部署形态下经 queue.worker.enabled=false 关闭）
	if config.Get().Queue.Worker.Enabled {
		if err := queue.Manager().StartWorker(); err != nil {
			return fmt.Errorf("启动队列消费者: %w", err)
		}
	}

	engine := gin.Default()

	// 配置可信代理
	if err := engine.SetTrustedProxies(config.Get().Server.TrustedProxies); err != nil {
		return fmt.Errorf("设置可信代理: %w", err)
	}

	// 注册跨域中间件
	engine.Use(middleware.CORS())

	// 注册全局接口节流中间件
	engine.Use(middleware.Throttle())

	// 注册数据库中间件
	engine.Use(database.Middleware())

	// 注册路由
	router.Setup(engine)

	cfg := config.Get()
	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: engine,
	}

	listenErr := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		listenErr <- err
	}()

	signalCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-listenErr:
		stopBackgroundServices()
		closeInfrastructure()
		if err != nil {
			return fmt.Errorf("启动服务: %w", err)
		}
		return nil
	case <-signalCtx.Done():
		log.Printf("[serve] 收到退出信号，开始优雅关闭")
	}

	// 后台任务/队列 worker 与 HTTP 连接 drain 并发执行；asynq 自身会在 ShutdownTimeout 后把未完成任务推回队列。
	// 入队客户端与缓存连接等基础设施在 HTTP drain 完成后关闭，避免中断仍在收尾的请求。
	backgroundDone := make(chan struct{})
	go func() {
		stopBackgroundServices()
		close(backgroundDone)
	}()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	shutdownErr := server.Shutdown(shutdownCtx)
	cancel()
	<-backgroundDone
	closeInfrastructure()
	if shutdownErr != nil {
		return fmt.Errorf("关闭 HTTP 服务: %w", shutdownErr)
	}
	return nil
}

// stopBackgroundServices 停止定时任务与队列 worker，等待进行中后台任务收尾
func stopBackgroundServices() {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		task.Manager().Stop(10 * time.Second)
	}()
	go func() {
		defer wg.Done()
		queue.Manager().StopWorker()
	}()
	wg.Wait()
}

// closeInfrastructure 关闭入队客户端与缓存连接资源；应在 HTTP 请求 drain 后调用
func closeInfrastructure() {
	queue.Manager().CloseClient()
	if err := cache.Close(); err != nil {
		log.Printf("[serve] 关闭缓存资源失败: %v", err)
	}
}
