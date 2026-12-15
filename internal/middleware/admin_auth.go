package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoAdmin "github.com/ai-go-hub/ai-go-admin/internal/repository/admin"

	"github.com/gin-gonic/gin"
)

const (
	// 上下文中存储管理员会话信息的键
	CtxAdminKey = "admin"
	// QueueMonCookieName 队列监控专用 HttpOnly 会话 Cookie 名
	QueueMonCookieName = "aigo_queue_sess"
)

// IsHTTPSRequest 判断当前请求是否经 HTTPS（含常见反代头）到达
func IsHTTPSRequest(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")), "https")
}

// ClearQueueMonCookie 下发过期指令清除浏览器端队列监控 Cookie
func ClearQueueMonCookie(c *gin.Context) {
	basePath := "/admin"
	if config.Initialized() {
		basePath = strings.TrimRight(config.Get().Server.AdminBaseRoutePath, "/")
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     QueueMonCookieName,
		Value:    "",
		Path:     basePath + "/queue/mon",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   IsHTTPSRequest(c),
		SameSite: http.SameSiteStrictMode,
	})
}

// 标识常量
const (
	FlagNeedLogin = "need_login" // 需要登录
	FlagLoggedIn  = "logged_in"  // 已经登录
)

// AdminAuth 管理员认证中间件，未登录时阻断请求
func AdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		session, msg := extractAdmin(c)
		if session != nil {
			c.Set(CtxAdminKey, session)
			c.Next()
		} else {
			httpx.Fail(c,
				httpx.WithMessage(msg),
				httpx.WithCode(http.StatusUnauthorized),
				httpx.WithData(gin.H{"type": FlagNeedLogin}),
			)
			c.Abort()
		}
	}
}

// AdminAuthOptional 可选管理员认证中间件，有 token 则注入管理员信息，没有也放行
func AdminAuthOptional() gin.HandlerFunc {
	return func(c *gin.Context) {
		if session, _ := extractAdmin(c); session != nil {
			c.Set(CtxAdminKey, session)
		}
		c.Next()
	}
}

// GetAdmin 从上下文中取出管理员信息，未登录时返回 nil
func GetAdmin(c *gin.Context) *dto.AdminSession {
	session, ok := c.Get(CtxAdminKey)
	if !ok {
		return nil
	}
	return session.(*dto.AdminSession)
}

// GetToken 从上下文中取出当前令牌字符串，未登录时返回空
func GetToken(c *gin.Context) string {
	session := GetAdmin(c)
	if session == nil {
		return ""
	}
	return session.Token
}

// extractAdmin 提取并验证 token，返回 (会话信息, 错误消息)
func extractAdmin(c *gin.Context) (*dto.AdminSession, string) {
	// 提取请求 token
	authHeader := c.GetHeader("authorization")

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, "请先登录"
	}

	return ValidateAdminToken(c, parts[1])
}

// ValidateAdminToken 校验令牌字符串并构建管理员会话，返回 (会话信息, 错误消息)
func ValidateAdminToken(c *gin.Context, tokenStr string) (*dto.AdminSession, string) {
	return validateAdminToken(c, token.Hash(tokenStr), tokenStr)
}

// ValidateAdminTokenHashed 按令牌哈希校验并构建管理员会话，避免调用方保存原始令牌
func ValidateAdminTokenHashed(c *gin.Context, hashedToken string) (*dto.AdminSession, string) {
	return validateAdminToken(c, hashedToken, "")
}

func validateAdminToken(c *gin.Context, hashedToken, sessionToken string) (*dto.AdminSession, string) {
	// 校验令牌（与 token.Service.Check 保持同一边界：now >= ExpiredAt 即过期）
	tk, err := token.Manager().GetHashed(c.Request.Context(), hashedToken)
	if err != nil || tk == nil || !time.Now().Before(tk.ExpiredAt) {
		return nil, "身份认证令牌失效，请重新登录"
	}

	// 仅允许管理员登录类型的令牌
	if tk.Type != token.TypeAdminLogin {
		return nil, "请重新登录"
	}

	// 查询管理员信息
	adminRepo := repoAdmin.NewAdminRepository()
	admin, err := adminRepo.Get(c.Request.Context(), repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(tk.UserID), 10),
	})
	if err != nil {
		return nil, "请重新登录"
	}

	// 检查账号状态
	if admin.Status == "disable" {
		return nil, "账号已被禁用"
	}

	return &dto.AdminSession{Admin: admin, Token: sessionToken}, ""
}
