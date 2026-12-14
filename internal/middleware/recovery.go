package middleware

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"

	"github.com/gin-gonic/gin"
)

// Recovery panic 恢复中间件
// 记录完整堆栈到结构化日志（自动携带 request_id）并返回统一格式的 500 响应；
// 连接已断开（broken pipe）时无法写入响应，仅记录日志
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}

			slog.ErrorContext(c.Request.Context(), "请求处理 panic",
				"error", rec,
				"path", c.Request.URL.Path,
				"stack", string(debug.Stack()),
			)

			if isBrokenPipe(rec) {
				c.Abort()
				return
			}

			httpx.Fail(c, httpx.WithCode(http.StatusInternalServerError), httpx.WithMessage("服务器内部错误"))
			c.Abort()
		}()
		c.Next()
	}
}

// isBrokenPipe 判断 panic 是否由连接断开（broken pipe / connection reset）引起
func isBrokenPipe(rec any) bool {
	err, ok := rec.(error)
	if !ok {
		return false
	}
	var ne *net.OpError
	if !errors.As(err, &ne) {
		return false
	}
	var se *os.SyscallError
	if !errors.As(ne, &se) {
		return false
	}
	msg := strings.ToLower(se.Error())
	return strings.Contains(msg, "broken pipe") || strings.Contains(msg, "connection reset by peer")
}
