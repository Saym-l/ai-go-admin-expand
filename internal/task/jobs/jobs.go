// Package jobs 内置定时任务实现，通过 init() 注册到任务处理器注册表
package jobs

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	repoAdmin "github.com/ai-go-hub/ai-go-admin/internal/repository/admin"
	repoAuth "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/auth"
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
	task.RegisterJob(task.Job{
		Name:     "admin_log_clean",
		Title:    "操作日志清理",
		CronExpr: "10 3 * * *",
		Params:   map[string]any{"keep_days": 90},
		Remark:   "每日凌晨 3:10 清理 90 天前的管理员操作日志，保留天数可通过任务参数 keep_days 调整",
		Handler:  adminLogClean,
	})
	task.RegisterJob(task.Job{
		Name:     "login_log_clean",
		Title:    "登录日志清理",
		CronExpr: "20 3 * * *",
		Params:   map[string]any{"keep_days": 90},
		Remark:   "每日凌晨 3:20 清理 90 天前的登录日志，保留天数可通过任务参数 keep_days 调整",
		Handler:  loginLogClean,
	})
}

// tokenClean 清理全部过期令牌
func tokenClean(ctx context.Context, _ map[string]any) error {
	return token.Manager().ClearExpired(ctx)
}

// crontabLogClean 清理 keep_days 天前的任务执行日志，keep_days 缺省为 30
func crontabLogClean(ctx context.Context, params map[string]any) error {
	keepDays, err := parseKeepDays(params, 30)
	if err != nil {
		return err
	}
	before := time.Now().AddDate(0, 0, -keepDays)
	_, err = repoCrontab.NewCrontabLogRepository().DeleteBefore(ctx, before)
	return err
}

// adminLogClean 清理 keep_days 天前的管理员操作日志，keep_days 缺省为 90
func adminLogClean(ctx context.Context, params map[string]any) error {
	keepDays, err := parseKeepDays(params, 90)
	if err != nil {
		return err
	}
	before := time.Now().AddDate(0, 0, -keepDays)
	_, err = repoAuth.NewAdminLogRepository().DeleteBefore(ctx, before)
	return err
}

// loginLogClean 清理 keep_days 天前的登录日志，keep_days 缺省为 90
func loginLogClean(ctx context.Context, params map[string]any) error {
	keepDays, err := parseKeepDays(params, 90)
	if err != nil {
		return err
	}
	before := time.Now().AddDate(0, 0, -keepDays)
	_, err = repoAdmin.NewLoginLogRepository().DeleteBefore(ctx, before)
	return err
}

// parseKeepDays 解析任务参数 keep_days，缺省返回 defaultDays
func parseKeepDays(params map[string]any, defaultDays int) (int, error) {
	const maxKeepDays = 36500 // 约 100 年，防止极大数值导致 AddDate 溢出误删全部日志
	v, ok := params["keep_days"]
	if !ok {
		return defaultDays, nil
	}
	days, ok := v.(float64)
	if !ok || math.IsNaN(days) || math.IsInf(days, 0) || days != math.Trunc(days) || days < 1 || days > maxKeepDays {
		return 0, fmt.Errorf("任务参数 keep_days 应为 1-%d 之间的整数", maxKeepDays)
	}
	return int(days), nil
}
