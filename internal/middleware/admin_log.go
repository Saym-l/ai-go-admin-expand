package middleware

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoAuth "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/auth"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"github.com/gin-gonic/gin"
)

const (
	// maxBodyLogSize 日志采样上限，仅决定日志里记录多少字节，不影响业务读取请求体
	maxBodyLogSize = 64 * 1024 // 64KB

	// CtxAdminLogTitleKey 控制器可通过 c.Set(CtxAdminLogTitleKey, "标题") 自定义日志标题
	// 若未设置，中间件将自动从数据库查询规则标题
	CtxAdminLogTitleKey = "admin_log_title"
)

// AdminLog 管理员操作日志中间件
// 全局中间件，通过路径前缀判断是否记录
func AdminLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		fullPath := c.FullPath()
		actualPath := c.Request.URL.Path
		if fullPath == "" {
			fullPath = actualPath
		}
		// 通配符路由（如 /admin/queue/mon/*filepath）记录真实请求路径，便于审计定位具体操作对象
		logURL := fullPath
		if strings.Contains(fullPath, "/*") {
			logURL = actualPath
		}

		// 构建权限检查路径，用于匹配 AdminRule 的 name 字段
		adminPath := strings.TrimRight(config.Get().Server.AdminBaseRoutePath, "/")
		checkPath := permission.BuildCheckPath(fullPath)

		// 仅记录管理后台写请求：
		// - 常规后台接口仅使用 POST（排除 /list 查询）
		// - 队列监控 asynqmon 的 API 使用 POST/PUT/DELETE/PATCH 写操作，一并纳入审计
		isQueueMonAPI := strings.HasPrefix(actualPath, adminPath+"/queue/mon/api/")
		isWriteMethod := c.Request.Method == http.MethodPost
		if isQueueMonAPI {
			switch c.Request.Method {
			case http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch:
				isWriteMethod = true
			}
		}
		if !strings.HasPrefix(actualPath, adminPath+"/") || !isWriteMethod || strings.HasSuffix(checkPath, "/list") {
			c.Next()
			return
		}

		// 采集请求体，采集结果只用于日志，下游读取到的仍是完整请求体
		bodyData := captureRequestBody(c.Request)

		// 放进 defer，handler panic 时也能落一条日志
		defer func() {
			// 提前捕获所有需要的数据，避免 goroutine 中读取已复用的 context
			adminID := uint(0)
			adminName := ""
			admin := GetAdmin(c)
			if admin != nil {
				adminID = admin.ID
				adminName = admin.Username
			}

			clientIP := httpx.ClientIP(c)
			userAgent := util.TruncateStr(httpx.UserAgent(c), 255)

			// 检查控制器层是否已设置自定义日志标题
			var customTitle string
			if v, ok := c.Get(CtxAdminLogTitleKey); ok {
				if s, ok := v.(string); ok {
					customTitle = s
				}
			}

			// 异步写入日志
			go func() {
				defer func() {
					if rec := recover(); rec != nil {
						slog.Error("写入操作日志 panic", "component", "admin_log", "url", logURL, "error", rec)
					}
				}()

				var title string
				repo := repoAuth.NewAdminLogRepository()
				if customTitle != "" {
					title = customTitle
				} else {
					title = repo.GetRuleTitle(context.Background(), checkPath)
				}

				entry := model.AdminLog{
					AdminID:   adminID,
					Username:  adminName,
					URL:       logURL,
					Title:     title,
					IP:        clientIP,
					UserAgent: userAgent,
				}
				if bodyData != "" {
					entry.Data = &bodyData
				}

				if err := repo.Create(context.Background(), &entry, repository.Options{}); err != nil {
					slog.Error("写入操作日志失败", "component", "admin_log", "url", logURL, "error", err)
				}
			}()
		}()

		c.Next()
	}
}

// captureRequestBody 采集请求体，返回写入日志的内容
// 返回空字符串表示本次不记录请求数据（非 JSON 请求、空请求体、长度未知/超限或读取失败）
//
// 策略：长度已知且不超过上限时整体读入再回填，其余情况一律不读请求体。
func captureRequestBody(r *http.Request) string {
	if r.Body == nil || r.Body == http.NoBody || !isJSONRequest(r) {
		return ""
	}

	// 超过上限：请求体可能很大，不读取，也不记录任何数据
	if r.ContentLength > maxBodyLogSize {
		return ""
	}

	// 长度未知（chunked 为 -1）或为空：无法确认能一次读完，不读取
	if r.ContentLength <= 0 {
		return ""
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyLogSize))
	if err != nil {
		// 底层流已损坏（断连等），下游读取同样会失败，此处不再回填
		slog.Warn("读取请求体失败，本次不记录请求数据", "component", "admin_log", "url", r.URL.Path, "error", err)
		return ""
	}

	r.Body = io.NopCloser(bytes.NewReader(body))

	return string(body)
}

// isJSONRequest 判断是否为 JSON 请求体
// 其余类型（multipart、octet-stream、SSE 等）不采集原始字节
func isJSONRequest(r *http.Request) bool {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return false
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}

	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}
