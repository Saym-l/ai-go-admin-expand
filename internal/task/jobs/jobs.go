// Package jobs 内置定时任务实现，通过 init() 注册到任务处理器注册表
package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	repoCrontab "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crontab"
	"github.com/ai-go-hub/ai-go-admin/internal/task"
)

func init() {
	task.RegisterJob(task.Job{
		Name:     "token_clean",
		Title:    "过期令牌清理",
		CronExpr: "0 3 * * *",
		Remark:   "每日凌晨 3 点清理过期令牌",
		Handler:  tokenClean,
	})
	task.RegisterJob(task.Job{
		Name:     "crontab_log_clean",
		Title:    "任务日志清理",
		CronExpr: "0 4 * * 0",
		Params:   map[string]any{"keep_days": 30},
		Remark:   "每周日凌晨 4 点清理 30 天前的任务执行日志，保留天数可通过任务参数 keep_days 调整",
		Handler:  crontabLogClean,
	})
}

// tokenClean 清理全部过期令牌
func tokenClean(ctx context.Context, _ map[string]any) error {
	return token.Manager().ClearExpired(ctx)
}

// crontabLogClean 清理 keep_days 天前的任务执行日志，keep_days 缺省为 30
func crontabLogClean(ctx context.Context, params map[string]any) error {
	keepDays := 30
	if v, ok := params["keep_days"]; ok {
		days, ok := v.(float64)
		if !ok || days < 1 {
			return fmt.Errorf("任务参数 keep_days 应为不小于 1 的数字")
		}
		keepDays = int(days)
	}

	before := time.Now().AddDate(0, 0, -keepDays)
	_, err := repoCrontab.NewCrontabLogRepository().DeleteBefore(ctx, before)
	return err
}
