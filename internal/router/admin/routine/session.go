package routine

import (
	handlerRoutine "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/routine"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		svc := svcRoutine.NewSessionService()
		h := handlerRoutine.NewSessionHandler(svc)

		subGroup := group.Group("/routine/session")
		h.RegisterRoutes(subGroup)
	})
}
