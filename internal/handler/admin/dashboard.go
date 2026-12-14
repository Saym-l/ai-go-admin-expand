package admin

import (
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAdmin "github.com/ai-go-hub/ai-go-admin/internal/service/admin"

	"github.com/gin-gonic/gin"
)

// DashboardHandler 控制台控制器
type DashboardHandler struct {
	svc *svcAdmin.DashboardService
}

// NewDashboardHandler 创建控制台控制器实例
func NewDashboardHandler(svc *svcAdmin.DashboardService) *DashboardHandler {
	return &DashboardHandler{svc: svc}
}

// Get 控制台聚合数据
func (h *DashboardHandler) Get(c *gin.Context) {
	httpx.Success(c, httpx.WithData(h.svc.Get(c.Request.Context())))
}

// RegisterRoutes 注册路由（控制台为登录后落地页，仅要求登录不设权限节点）
func (h *DashboardHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/dashboard", middleware.AdminAuth(), h.Get)
}
