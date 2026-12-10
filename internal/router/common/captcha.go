package common

import (
	handlerCommon "github.com/ai-go-hub/ai-go-admin/internal/handler/common"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcCommon "github.com/ai-go-hub/ai-go-admin/internal/service/common"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.Register(func(r *gin.Engine) {
		svc := svcCommon.NewCaptchaService()
		h := handlerCommon.NewCaptchaHandler(svc)

		group := r.Group("/common/captcha")
		h.RegisterRoutes(group)
	})
}
