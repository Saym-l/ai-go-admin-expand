// Package log 结构化日志基础设施
//
// 基于标准库 log/slog：Init 按配置装配全局默认 logger（级别/格式/stdout+文件双写），
// 自定义 handler 在输出时自动从 context 提取 request_id 附加到每条记录。
//
// 业务代码直接使用 slog 包级函数即可，无需引入本包以外的任何封装：
//
//	slog.InfoContext(ctx, "消息", "key", value)   // 有 context 时优先用 Context 版本（自动携带 request_id）
//	slog.Info("启动完成", "port", 8080)            // 启动/停机无 context 场景直接用包级函数
package log

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"

	"github.com/gin-gonic/gin"
	"gopkg.in/natefinch/lumberjack.v2"
)

// requestIDKey 请求 ID 的 context 键
type requestIDKey struct{}

// WithRequestID 将请求 ID 注入 context
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID 从 context 取出请求 ID，不存在时返回空串
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// contextHandler 包装 slog.Handler，输出时自动附加 context 中的 request_id
type contextHandler struct {
	slog.Handler
}

// Handle 输出日志记录，若 context 携带 request_id 则附加为固定属性
func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs 返回携带固定属性的新 handler
func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{h.Handler.WithAttrs(attrs)}
}

// WithGroup 返回携带分组的新 handler
func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{h.Handler.WithGroup(name)}
}

// Init 初始化全局结构化日志，必须在 config.Init 之后调用
func Init() {
	cfg := config.Get().Log

	var level slog.Level
	switch strings.ToLower(cfg.Level) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	format := strings.ToLower(cfg.Format)
	if format == "" {
		if gin.Mode() == gin.DebugMode {
			format = "text"
		} else {
			format = "json"
		}
	}

	var w io.Writer = os.Stdout
	if cfg.File.Enabled && strings.TrimSpace(cfg.File.Path) != "" {
		w = io.MultiWriter(os.Stdout, &lumberjack.Logger{
			Filename:   cfg.File.Path,
			MaxSize:    cfg.File.MaxSize,
			MaxBackups: cfg.File.MaxBackups,
			MaxAge:     cfg.File.MaxAge,
		})
	}

	opts := &slog.HandlerOptions{Level: level}
	var base slog.Handler
	if format == "json" {
		base = slog.NewJSONHandler(w, opts)
	} else {
		base = slog.NewTextHandler(w, opts)
	}
	slog.SetDefault(slog.New(&contextHandler{base}))
}
