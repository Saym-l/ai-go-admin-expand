package routine

import (
	"strconv"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

// CrontabHandler 定时任务控制器
type CrontabHandler struct {
	*handler.Handler[model.Crontab]
	svc *svcRoutine.CrontabService
}

// NewCrontabHandler 创建定时任务控制器实例
func NewCrontabHandler(svc *svcRoutine.CrontabService) *CrontabHandler {
	return &CrontabHandler{
		Handler: handler.NewHandler(svc,
			handler.WithOmitFields(handler.ActionFields{
				Create: []string{"id", "last_run_at"},
				Update: []string{"id", "last_run_at"},
			}),
		),
		svc: svc,
	}
}

// Handlers 获取全部已注册的任务处理器
func (h *CrontabHandler) Handlers(c *gin.Context) {
	httpx.Success(c, httpx.WithData(gin.H{"list": h.svc.Handlers()}))
}

// Run 立即执行一次任务
func (h *CrontabHandler) Run(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("pk"), 10, 64)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: 主键无效"))
		return
	}
	if err := h.svc.Run(c.Request.Context(), uint(id)); err != nil {
		httpx.Fail(c, httpx.WithMessage("执行失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithMessage("已触发执行，请稍后查看执行日志"))
}

// RegisterRoutes 注册路由
func (h *CrontabHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
	group.POST("/run/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Run)
	group.GET("/handlers", middleware.AdminAuth(), h.Handlers)
}
