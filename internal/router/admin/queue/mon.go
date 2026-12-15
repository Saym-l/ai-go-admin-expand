// Package queue 队列监控（asynqmon）嵌入挂载
package queue

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynqmon"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
)

const (
	// monPermRule 队列监控菜单权限节点（对应迁移 queue/000001_queue_menu.up.sql）
	monPermRule = "queue-mon"
	// monSessionTTL 专用监控会话 Cookie 有效期
	monSessionTTL = 2 * time.Hour
	// monSessionCachePrefix 队列监控短期会话缓存前缀
	monSessionCachePrefix = "queue:mon_sess:"
)

// monSession 存入缓存的队列监控短期会话，与主登录令牌联动
type monSession struct {
	AdminID       uint   `json:"admin_id"`
	MainTokenHash string `json:"main_token_hash"`
}

// zhCNJS 汉化注入脚本：asynqmon 无多语言机制，
// 以 MutationObserver 在浏览器端替换可见文本（不触碰 JS 逻辑）
//
//go:embed zh_cn.js
var zhCNJS string

var (
	handlersMu sync.Mutex
	handlers   []*asynqmon.HTTPHandler
)

// Close 关闭已注册的所有 asynqmon HTTPHandler 底层 Redis 连接池
func Close() error {
	handlersMu.Lock()
	list := handlers
	handlers = nil
	handlersMu.Unlock()

	var firstErr error
	for _, h := range list {
		if err := h.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		basePath := strings.TrimRight(config.Get().Server.AdminBaseRoutePath, "/")
		monPath := "/queue/mon"
		fullMonPath := basePath + monPath
		sessionPath := "/queue/mon-session"
		fullSessionPath := basePath + sessionPath

		h := asynqmon.New(asynqmon.Options{
			RootPath:     fullMonPath,
			RedisConnOpt: queue.RedisConnOpt(),
		})
		handlersMu.Lock()
		handlers = append(handlers, h)
		handlersMu.Unlock()

		// 专用短期会话签发接口：使用独立路径避免与 /queue/mon/*filepath 通配符冲突
		group.POST(sessionPath, middleware.AdminAuth(), createSessionHandler(fullMonPath))

		sub := group.Group(monPath, cookieAuth(fullMonPath, fullSessionPath))
		wrapped := gin.WrapH(localizeHTML(h))
		sub.Any("", wrapped)
		sub.Any("/*filepath", wrapped)
	})
}

// createSessionHandler 校验管理员 RBAC 权限后下发 HttpOnly + SameSite=Strict 专用短期 Cookie
func createSessionHandler(cookiePath string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Set(middleware.CtxAdminLogTitleKey, "队列监控鉴权")

		admin := middleware.GetAdmin(c)
		if admin == nil {
			httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("请先登录"))
			return
		}

		allowed, err := permission.New().Check(c.Request.Context(), admin.ID, []string{monPermRule}, "AND")
		if err != nil {
			httpx.Fail(c, httpx.WithCode(http.StatusInternalServerError), httpx.WithMessage("权限校验失败"))
			return
		}
		if !allowed {
			httpx.Fail(c, httpx.WithCode(http.StatusForbidden), httpx.WithMessage("无权限访问队列监控"))
			return
		}

		rawBytes := make([]byte, 32)
		if _, err := rand.Read(rawBytes); err != nil {
			httpx.Fail(c, httpx.WithCode(http.StatusInternalServerError), httpx.WithMessage("生成监控会话失败"))
			return
		}
		rawSess := hex.EncodeToString(rawBytes)

		sess := monSession{
			AdminID:       admin.ID,
			MainTokenHash: token.Hash(admin.Token),
		}
		if err := cache.Set(c.Request.Context(), monSessionKey(rawSess), sess, monSessionTTL); err != nil {
			httpx.Fail(c, httpx.WithCode(http.StatusInternalServerError), httpx.WithMessage("保存监控会话失败"))
			return
		}

		http.SetCookie(c.Writer, &http.Cookie{
			Name:     middleware.QueueMonCookieName,
			Value:    rawSess,
			Path:     cookiePath,
			MaxAge:   int(monSessionTTL.Seconds()),
			HttpOnly: true,
			Secure:   middleware.IsHTTPSRequest(c),
			SameSite: http.SameSiteStrictMode,
		})
		httpx.Success(c)
	}
}

func monSessionKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return monSessionCachePrefix + hex.EncodeToString(sum[:])
}

// localizeHTML 拦截 SPA 页面响应并注入汉化脚本。
//
// API 与静态资源直通；页面类请求（无静态资源扩展名）经 recorder 捕获，
// HTML 内容在 </head> 前内联注入脚本。asynqmon 对 SPA 路由统一回退渲染
// index.html，故仅按扩展名区分即可覆盖全部页面响应。
func localizeHTML(next http.Handler) http.Handler {
	headTag := []byte("</head>")
	inject := []byte("<script>" + zhCNJS + "</script></head>")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/api/") || isAssetPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)

		body := rec.Body.Bytes()
		modified := false
		if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "text/html") {
			if idx := bytes.Index(body, headTag); idx >= 0 {
				out := make([]byte, 0, len(body)-len(headTag)+len(inject))
				out = append(out, body[:idx]...)
				out = append(out, inject...)
				out = append(out, body[idx+len(headTag):]...)
				body = out
				modified = true
			}
		}

		for k, vs := range rec.Header() {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.Header().Del("Content-Length")
		if modified {
			w.Header().Del("ETag")
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(body)
	})
}

// isAssetPath 按扩展名识别静态资源（js/css/图片/字体/manifest 等）
func isAssetPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".mjs", ".css", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg",
		".webp", ".avif", ".ico", ".json", ".txt", ".xml", ".wasm",
		".woff", ".woff2", ".ttf", ".eot", ".otf", ".webmanifest":
		return true
	}
	return false
}

// isSameOriginWrite 检查写请求是否来自同源，防御跨站 CSRF 触发队列删除/暂停等操作
func isSameOriginWrite(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}

	if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" {
		if !strings.EqualFold(sfs, "same-origin") {
			return false
		}
	}

	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		u, err := url.Parse(origin)
		return err == nil && strings.EqualFold(u.Host, r.Host)
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		u, err := url.Parse(referer)
		return err == nil && strings.EqualFold(u.Host, r.Host)
	}
	// 非浏览器或剥离了 Origin/Referer 的写请求，仅在明确同源 Sec-Fetch-Site 时放行
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "same-origin")
}

// wantsHTMLPage 判断请求是否期望返回 HTML 引导页/提示页（排除 API 与静态资源）
func wantsHTMLPage(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if strings.Contains(r.URL.Path, "/api/") || isAssetPath(r.URL.Path) {
		return false
	}
	accept := r.Header.Get("Accept")
	return accept == "" || strings.Contains(accept, "text/html") || strings.Contains(accept, "*/*")
}

// cookieAuth 队列监控专用 HttpOnly Cookie + RBAC + 同源 CSRF 校验中间件
func cookieAuth(cookiePath string, sessionPath string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isSameOriginWrite(c.Request) {
			c.Header("Cache-Control", "no-store")
			c.AbortWithStatus(http.StatusForbidden)
			return
		}

		if rawSess, err := c.Cookie(middleware.QueueMonCookieName); err == nil && rawSess != "" {
			if sess, ok, err := cache.Get[monSession](c.Request.Context(), monSessionKey(rawSess)); err == nil && ok && sess.MainTokenHash != "" {
				if adminSession, _ := middleware.ValidateAdminTokenHashed(c, sess.MainTokenHash); adminSession != nil && adminSession.ID == sess.AdminID {
					allowed, permErr := permission.New().Check(c.Request.Context(), adminSession.ID, []string{monPermRule}, "AND")
					if permErr != nil {
						c.Header("Cache-Control", "no-store")
						c.AbortWithStatus(http.StatusInternalServerError)
						return
					}
					if !allowed {
						c.Header("Cache-Control", "no-store")
						if wantsHTMLPage(c.Request) {
							c.Data(http.StatusForbidden, "text/html; charset=utf-8", []byte(messageHTML("无权限访问队列监控")))
							c.Abort()
							return
						}
						c.AbortWithStatus(http.StatusForbidden)
						return
					}

					c.Set(middleware.CtxAdminKey, adminSession)
					if strings.Contains(c.Request.URL.Path, "/api/") {
						c.Set(middleware.CtxAdminLogTitleKey, "队列监控操作")
					}
					c.Next()
					return
				}
			}
		}

		// 会话不存在或已失效：主动清除浏览器侧残留 Cookie，禁止代理/浏览器缓存失败响应
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     middleware.QueueMonCookieName,
			Value:    "",
			Path:     cookiePath,
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   middleware.IsHTTPSRequest(c),
			SameSite: http.SameSiteStrictMode,
		})
		c.Header("Cache-Control", "no-store")

		// API 请求与静态资源一律返回 401，避免浏览器把引导页 HTML 当作 JS/CSS 解析
		if !wantsHTMLPage(c.Request) {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		// 页面请求返回引导页：携带同源 localStorage 主令牌向后端换取 HttpOnly 短期 Cookie
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(bootstrapHTML(sessionPath)))
		c.Abort()
	}
}

func messageHTML(msg string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>队列监控</title></head>
<body><p id="tip" style="font-family:sans-serif;padding:2em;color:#666"></p>
<script>document.getElementById('tip').textContent = %s</script>
</body></html>
`, strconv.Quote(msg))
}

// bootstrapHTML 引导页：从同源 localStorage 读取主令牌，经 POST /admin/queue/mon-session 换取 HttpOnly 短期 Cookie 后重载。
//
// 主登录令牌绝不写入 document.cookie；localStorage 键 ai-go-admin-info 与前端 cacheKey.ts 的 ADMIN_INFO 对应。
func bootstrapHTML(sessionPath string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>队列监控</title></head>
<body><p id="tip" style="font-family:sans-serif;padding:2em;color:#666">正在建立安全会话...</p>
<script>
(function () {
	var tip = function (msg) {
		document.getElementById('tip').textContent = msg
	}
	var token = ''
	try {
		token = (JSON.parse(localStorage.getItem('ai-go-admin-info') || '{}') || {}).token || ''
	} catch (e) {}
	if (!token) {
		tip('请先登录后台后再访问队列监控')
		return
	}
	fetch(%s, {
		method: 'POST',
		credentials: 'same-origin',
		headers: { 'Authorization': 'Bearer ' + token }
	}).then(function (resp) {
		return resp.json().catch(function () { return { code: resp.status } })
	}).then(function (body) {
		if (body && body.code === 0) {
			location.reload()
			return
		}
		if (body && body.code === 403) {
			tip(body.message || '无权限访问队列监控')
			return
		}
		tip((body && body.message) || '登录状态已失效，请重新登录后台后刷新本页')
	}).catch(function () {
		tip('建立监控会话失败，请稍后刷新重试')
	})
})()
</script></body></html>
`, strconv.Quote(sessionPath))
}
