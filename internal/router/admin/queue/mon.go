// Package queue 队列监控（asynqmon）嵌入挂载
package queue

import (
	_ "embed"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynqmon"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
)

// cookieName 队列监控鉴权 cookie 名
//
// asynqmon 是独立 SPA，其 API 请求无法携带后台 Authorization 头，
// 故经 cookie 传递同一登录令牌：未登录时返回引导页，引导页脚本从同源
// localStorage 读取令牌写入 cookie 后重载（见 bootstrapHTML）。
const cookieName = "aigo_queue_token"

// zhCNJS 汉化注入脚本：asynqmon 无多语言机制，
// 以 MutationObserver 在浏览器端替换可见文本（不触碰 JS 逻辑）
//
//go:embed zh_cn.js
var zhCNJS string

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		monPath := "/queue/mon"
		h := asynqmon.New(asynqmon.Options{
			RootPath:     config.Get().Server.AdminBaseRoutePath + monPath,
			RedisConnOpt: queue.RedisConnOpt(),
		})

		sub := group.Group(monPath, cookieAuth())
		wrapped := gin.WrapH(localizeHTML(h))
		sub.Any("", wrapped)
		sub.Any("/*filepath", wrapped)
	})
}

// localizeHTML 拦截 SPA 页面响应并注入汉化脚本。
//
// API 与静态资源直通；页面类请求（无静态资源扩展名）经 recorder 捕获，
// HTML 内容在 </head> 前内联注入脚本。asynqmon 对 SPA 路由统一回退渲染
// index.html，故仅按扩展名区分即可覆盖全部页面响应。
func localizeHTML(next http.Handler) http.Handler {
	inject := []byte("<script>" + zhCNJS + "</script></head>")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/api/") || isAssetPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)

		body := rec.Body.Bytes()
		if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "text/html") {
			if idx := strings.Index(string(body), "</head>"); idx >= 0 {
				out := make([]byte, 0, len(body)+len(inject))
				out = append(out, body[:idx]...)
				out = append(out, inject...)
				out = append(out, body[idx+len("</head>"):]...)
				body = out
			}
		}

		for k, vs := range rec.Header() {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.Header().Del("Content-Length")
		w.WriteHeader(rec.Code)
		_, _ = w.Write(body)
	})
}

// isAssetPath 按扩展名识别静态资源（js/css/图片/字体/manifest 等）
func isAssetPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".css", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg",
		".ico", ".json", ".txt", ".woff", ".woff2", ".ttf", ".webmanifest":
		return true
	}
	return false
}

// cookieAuth 队列监控 cookie 鉴权中间件
//
// 验证通过则注入管理员会话（与 AdminAuth 行为一致）；
// 失败时 API 请求返回 401，页面请求返回引导页 HTML。
// 注意：asynqmon 子路径动态多变，无法映射固定权限节点，故仅做登录级鉴权，
// 入口可见性由菜单权限控制。
func cookieAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if tokenStr, err := c.Cookie(cookieName); err == nil && tokenStr != "" {
			if session, _ := middleware.ValidateAdminToken(c, tokenStr); session != nil {
				c.Set(middleware.CtxAdminKey, session)
				c.Next()
				return
			}
		}

		// API 请求返回 401（SPA 已加载后的令牌失效场景）
		if strings.Contains(c.Request.URL.Path, "/api/") {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		// 页面请求返回引导页：脚本从同源 localStorage 读令牌写 cookie 后重载
		cookiePath := config.Get().Server.AdminBaseRoutePath + "/queue/mon"
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(bootstrapHTML(cookiePath)))
		c.Abort()
	}
}

// bootstrapHTML 引导页：从同源 localStorage 读取后台登录令牌写入 cookie 并重载。
//
// 防循环：cookie 中的令牌与 localStorage 一致（已尝试过仍验证失败）时不再重载，
// 提示重新登录。localStorage 键 ai-go-admin-info 与前端 cacheKey.ts 的 ADMIN_INFO 对应。
func bootstrapHTML(cookiePath string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>队列监控</title></head>
<body><script>
(function () {
	var tip = function (msg) {
		document.body.innerHTML = '<p style="font-family:sans-serif;padding:2em;color:#666">' + msg + '</p>'
	}
	var token = ''
	try {
		token = (JSON.parse(localStorage.getItem('ai-go-admin-info') || '{}') || {}).token || ''
	} catch (e) {}
	if (!token) {
		tip('请先登录后台后再访问队列监控')
		return
	}
	var m = document.cookie.match(/(?:^|;\s*)%s=([^;]+)/)
	if (m && m[1] === token) {
		tip('登录状态已失效，请重新登录后台后刷新本页')
		return
	}
	document.cookie = '%s=' + token + '; path=%s; SameSite=Lax'
	location.reload()
})()
</script></body></html>
`, cookieName, cookieName, cookiePath)
}
