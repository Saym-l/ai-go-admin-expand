// Package worker 独立队列消费者命令
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	aglog "github.com/ai-go-hub/ai-go-admin/internal/infra/log"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	_ "github.com/ai-go-hub/ai-go-admin/internal/infra/queue/jobs" // 空白导入注册队列任务处理器
)

// NewCommand 返回启动队列消费者的 worker 命令
//
// 独立部署形态：serve 进程设 queue.worker.enabled=false，由本命令独立消费，
// 便于按需独立伸缩。多实例运行时各 worker 天然竞争消费，无需额外协调。
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:           "worker",
		Short:         "启动队列消费者",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          Run,
	}
}

// Run 启动队列消费者，阻塞至收到退出信号后优雅停止
func Run(cmd *cobra.Command, args []string) error {
	if err := config.Init(); err != nil {
		return fmt.Errorf("初始化配置: %w", err)
	}

	// 初始化结构化日志（须在配置加载之后、其余组件之前）
	aglog.Init()

	loc, err := time.LoadLocation(config.Get().App.Timezone)
	if err != nil {
		return fmt.Errorf("加载时区: %w", err)
	}
	time.Local = loc

	// 任务处理器可能依赖数据库（如邮件任务读取系统配置）
	if err := database.Init(); err != nil {
		return fmt.Errorf("初始化数据库: %w", err)
	}
	defer func() {
		if err := cache.Close(); err != nil {
			slog.Warn("关闭缓存资源失败", "component", "worker", "error", err)
		}
		if err := database.Close(); err != nil {
			slog.Warn("关闭数据库连接失败", "component", "worker", "error", err)
		}
	}()

	if err := queue.Manager().StartWorker(); err != nil {
		return fmt.Errorf("启动队列消费者: %w", err)
	}

	// 阻塞至退出信号，优雅停止：不再取新任务并等待进行中任务完成
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	// 收到首个信号后立即恢复默认信号处理，允许二次 Ctrl+C 强退
	stop()
	slog.Info("收到退出信号，开始优雅关闭", "component", "worker")
	queue.Manager().Shutdown()
	slog.Info("优雅关闭完成", "component", "worker")
	return nil
}
