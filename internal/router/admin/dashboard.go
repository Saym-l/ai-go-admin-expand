package admin

import (
	handlerAdmin "github.com/ai-go-hub/ai-go-admin/internal/handler/admin"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcAdmin "github.com/ai-go-hub/ai-go-admin/internal/service/admin"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		h := handlerAdmin.NewDashboardHandler(svcAdmin.NewDashboardService())
		h.RegisterRoutes(group)
	})
}
