package routine

import (
	handlerRoutine "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/routine"
	repoCrontab "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crontab"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		repo := repoCrontab.NewCrontabRepository()
		svc := svcRoutine.NewCrontabService(repo)
		h := handlerRoutine.NewCrontabHandler(svc)

		subGroup := group.Group("/routine/crontab")
		h.RegisterRoutes(subGroup)

		logRepo := repoCrontab.NewCrontabLogRepository()
		logSvc := svcRoutine.NewCrontabLogService(logRepo)
		logH := handlerRoutine.NewCrontabLogHandler(logSvc)

		logGroup := group.Group("/routine/crontab/log")
		logH.RegisterRoutes(logGroup)
	})
}
