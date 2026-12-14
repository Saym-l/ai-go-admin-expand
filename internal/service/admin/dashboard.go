package admin

import (
	"context"
	"runtime"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/model"

	"gorm.io/gorm"
)

// processStarted 进程启动时间，用于计算运行时长
var processStarted = time.Now()

// DashboardService 控制台数据服务
type DashboardService struct{}

// NewDashboardService 创建控制台数据服务实例
func NewDashboardService() *DashboardService {
	return &DashboardService{}
}

// Stats 控制台聚合数据
type Stats struct {
	System     SystemStats  `json:"system"`
	DB         DBStats      `json:"db"`
	Redis      RedisStats   `json:"redis"`
	Counts     CountStats   `json:"counts"`
	LoginTrend []TrendPoint `json:"login_trend"`
}

type SystemStats struct {
	GoVersion    string `json:"go_version"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	Goroutines   int    `json:"goroutines"`
	MemAllocMB   uint64 `json:"mem_alloc_mb"`
	UptimeSecond int64  `json:"uptime_second"`
}

type DBStats struct {
	OpenConns int `json:"open_conns"`
	InUse     int `json:"in_use"`
	Idle      int `json:"idle"`
}

type RedisStats struct {
	Connected bool                  `json:"connected"`
	Pool      *token.RedisPoolStats `json:"pool"`
}

type CountStats struct {
	Admins         int64 `json:"admins"`
	SessionsOnline int   `json:"sessions_online"`
	LoginToday     int64 `json:"login_today"`
	CrontabEnabled int64 `json:"crontab_enabled"`
}

type TrendPoint struct {
	Date    string `json:"date"`
	Success int64  `json:"success"`
	Fail    int64  `json:"fail"`
}

// Get 聚合控制台数据（各项独立容错，单项失败不影响整体）
func (s *DashboardService) Get(ctx context.Context) *Stats {
	stats := &Stats{}

	// 运行时信息
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	stats.System = SystemStats{
		GoVersion:    runtime.Version(),
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		Goroutines:   runtime.NumGoroutine(),
		MemAllocMB:   mem.Alloc / 1024 / 1024,
		UptimeSecond: int64(time.Since(processStarted).Seconds()),
	}

	// 数据库连接池
	if sqlDB, err := database.DB().DB(); err == nil {
		dbStats := sqlDB.Stats()
		stats.DB = DBStats{OpenConns: dbStats.OpenConnections, InUse: dbStats.InUse, Idle: dbStats.Idle}
	}

	// Redis 连通性（token 驱动为 redis 时复用其连接探活）
	stats.Redis = RedisStats{Connected: token.Manager().Ping(ctx) == nil, Pool: token.Manager().PoolStats()}

	// 业务计数
	stats.Counts = CountStats{
		Admins:         countRows(ctx, model.Admin{}, ""),
		CrontabEnabled: countRows(ctx, model.Crontab{}, "status = 'enable'"),
		LoginToday:     countRows(ctx, model.LoginLog{}, "created_at >= CURRENT_DATE"),
	}
	if sessions, err := token.Manager().ListAll(ctx, token.TypeAdminLogin); err == nil {
		now := time.Now()
		for _, tk := range sessions {
			if now.Before(tk.ExpiredAt) {
				stats.Counts.SessionsOnline++
			}
		}
	}

	stats.LoginTrend = s.loginTrend(ctx)
	return stats
}

// loginTrend 近 7 天登录成功/失败趋势（含无数据日期补零）
func (s *DashboardService) loginTrend(ctx context.Context) []TrendPoint {
	table := database.DB().NamingStrategy.TableName("login_logs")
	type row struct {
		Date   string
		Status string
		Cnt    int64
	}
	var rows []row
	days := 7
	database.DB().WithContext(ctx).Raw(
		`SELECT to_char(created_at, 'YYYY-MM-DD') AS date, status, count(*) AS cnt
		 FROM ` + table + `
		 WHERE created_at >= CURRENT_DATE - INTERVAL '6 days'
		 GROUP BY date, status`,
	).Scan(&rows)

	byDate := make(map[string]*TrendPoint, days)
	points := make([]TrendPoint, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		points = append(points, TrendPoint{Date: d})
		byDate[d] = &points[len(points)-1]
	}
	for _, r := range rows {
		p, ok := byDate[r.Date]
		if !ok {
			continue
		}
		if r.Status == "success" {
			p.Success = r.Cnt
		} else {
			p.Fail = r.Cnt
		}
	}
	return points
}

// countRows 通用行数统计（cond 为空则全表）
func countRows[T any](ctx context.Context, model T, cond string) int64 {
	var cnt int64
	var err error
	if cond != "" {
		cnt, err = gorm.G[T](database.DB().Where(cond)).Count(ctx, "*")
	} else {
		cnt, err = gorm.G[T](database.DB()).Count(ctx, "*")
	}
	if err != nil {
		return 0
	}
	return cnt
}
