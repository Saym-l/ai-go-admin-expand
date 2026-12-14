package middleware

import (
	"log/slog"
	"regexp"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/log"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// RequestIDHeader 请求 ID 的 HTTP 头名，响应头同名回写
const RequestIDHeader = "X-Request-Id"

// requestIDPattern 外部传入请求 ID 的合法字符集，防止日志注入
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// RequestID 请求 ID 中间件
// 优先沿用调用方/代理传入的 X-Request-Id（限字符集与长度），否则生成 UUID v7；
// 注入请求 context（slog 输出时自动携带）并回写响应头
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)
		if !requestIDPattern.MatchString(id) {
			id = uuid.Must(uuid.NewV7()).String()
		}
		c.Request = c.Request.WithContext(log.WithRequestID(c.Request.Context(), id))
		c.Header(RequestIDHeader, id)
		c.Next()
	}
}

// AccessLog HTTP 访问日志中间件
// 每个请求一行：5xx 记 error、4xx 记 warn、其余记 info；请求 panic 由 Recovery 捕获后此处如实记录 5xx
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"elapsed_ms", float64(time.Since(start).Microseconds()) / 1000,
			"ip", c.ClientIP(),
			"bytes", c.Writer.Size(),
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "error", c.Errors.String())
		}

		ctx := c.Request.Context()
		switch {
		case status >= 500:
			slog.ErrorContext(ctx, "HTTP 请求", attrs...)
		case status >= 400:
			slog.WarnContext(ctx, "HTTP 请求", attrs...)
		default:
			slog.InfoContext(ctx, "HTTP 请求", attrs...)
		}
	}
}
