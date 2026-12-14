package routine

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

// LoginLogHandler 登录日志控制器
type LoginLogHandler struct {
	*handler.Handler[model.LoginLog]
	svc *svcRoutine.LoginLogService
}

// NewLoginLogHandler 创建登录日志控制器实例
func NewLoginLogHandler(svc *svcRoutine.LoginLogService) *LoginLogHandler {
	return &LoginLogHandler{
		Handler: handler.NewHandler(svc),
		svc:     svc,
	}
}

// RegisterRoutes 注册路由（日志为只读数据，仅开放列表与删除）
func (h *LoginLogHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
	group.POST("/delete", middleware.AdminAuth(), middleware.AdminPermission(), h.Delete)
}
