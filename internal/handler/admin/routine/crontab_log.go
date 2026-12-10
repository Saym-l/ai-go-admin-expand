package routine

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

// CrontabLogHandler 定时任务执行日志控制器
type CrontabLogHandler struct {
	*handler.Handler[model.CrontabLog]
}

// NewCrontabLogHandler 创建定时任务执行日志控制器实例
func NewCrontabLogHandler(svc *svcRoutine.CrontabLogService) *CrontabLogHandler {
	return &CrontabLogHandler{
		Handler: handler.NewHandler(svc),
	}
}

// RegisterRoutes 注册路由，执行日志为只读数据，仅暴露列表接口
func (h *CrontabLogHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
}
