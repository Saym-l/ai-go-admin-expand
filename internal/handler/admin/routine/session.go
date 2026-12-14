package routine

import (
	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

// SessionHandler 在线会话（登录设备）控制器
type SessionHandler struct {
	svc *svcRoutine.SessionService
}

// NewSessionHandler 创建在线会话控制器实例
func NewSessionHandler(svc *svcRoutine.SessionService) *SessionHandler {
	return &SessionHandler{svc: svc}
}

// List 全部管理员账号的在线会话（POST，与通用表格过滤协议一致）
func (h *SessionHandler) List(c *gin.Context) {
	var filter svcRoutine.ListFilter
	if err := c.ShouldBindJSON(&filter); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	items, total, err := h.svc.List(c.Request.Context(), middleware.GetToken(c), filter)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("获取会话列表失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": items, "total": total}))
}

// Delete 下线指定会话
func (h *SessionHandler) Delete(c *gin.Context) {
	var req dto.SessionDeleteRequest
	if err := c.ShouldBind(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	if err := h.svc.Delete(c.Request.Context(), req.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("下线失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithMessage("已下线"))
}

// DeleteUser 下线指定管理员的全部会话
func (h *SessionHandler) DeleteUser(c *gin.Context) {
	var req dto.SessionDeleteUserRequest
	if err := c.ShouldBind(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	count, err := h.svc.DeleteByUser(c.Request.Context(), req.AdminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("操作失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"count": count}))
}

// RegisterRoutes 注册路由
func (h *SessionHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
	group.POST("/delete", middleware.AdminAuth(), middleware.AdminPermission(), h.Delete)
	group.POST("/delete-user", middleware.AdminAuth(), middleware.AdminPermission(), h.DeleteUser)
}
