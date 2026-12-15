package log

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// GormLogger 实现 gorm logger.Interface，日志经 slog 输出
// 借助 contextHandler，ctx 中的 request_id 会自动附加到每条 SQL 日志
type GormLogger struct {
	slowThreshold time.Duration
}

// NewGormLogger 创建 GORM 日志适配器，slowThreshold 为慢 SQL 阈值
func NewGormLogger(slowThreshold time.Duration) *GormLogger {
	return &GormLogger{slowThreshold: slowThreshold}
}

// LogMode 实现 logger.Interface，日志级别由 slog 全局配置控制，此处原样返回
func (l *GormLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface {
	return l
}

// Info 实现 logger.Interface
func (l *GormLogger) Info(ctx context.Context, msg string, args ...any) {
	slog.InfoContext(ctx, fmt.Sprintf(msg, args...), "component", "gorm")
}

// Warn 实现 logger.Interface
func (l *GormLogger) Warn(ctx context.Context, msg string, args ...any) {
	slog.WarnContext(ctx, fmt.Sprintf(msg, args...), "component", "gorm")
}

// Error 实现 logger.Interface
func (l *GormLogger) Error(ctx context.Context, msg string, args ...any) {
	slog.ErrorContext(ctx, fmt.Sprintf(msg, args...), "component", "gorm")
}

// ParamsFilter 去除 SQL 日志中的真实参数，只保留占位符，避免慢 SQL/错误日志泄露密码、密钥等敏感值
func (l *GormLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

// Trace 实现 logger.Interface：执行错误记 error、超慢阈值记 warn、其余在 debug 级别输出
func (l *GormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	sql, rows := fc()
	attrs := []any{
		"component", "gorm",
		"elapsed_ms", float64(elapsed.Microseconds()) / 1000,
		"rows", rows,
		"sql", sql,
	}

	switch {
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
		attrs = append(attrs, "error", err)
		slog.ErrorContext(ctx, "SQL 执行错误", attrs...)
	case l.slowThreshold > 0 && elapsed > l.slowThreshold:
		slog.WarnContext(ctx, "慢 SQL", attrs...)
	default:
		slog.DebugContext(ctx, "SQL", attrs...)
	}
}
