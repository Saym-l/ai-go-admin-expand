package routine

import (
	handlerRoutine "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/routine"
	repoAdmin "github.com/ai-go-hub/ai-go-admin/internal/repository/admin"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		repo := repoAdmin.NewLoginLogRepository()
		svc := svcRoutine.NewLoginLogService(repo)
		h := handlerRoutine.NewLoginLogHandler(svc)

		subGroup := group.Group("/routine/login-log")
		h.RegisterRoutes(subGroup)
	})
}
