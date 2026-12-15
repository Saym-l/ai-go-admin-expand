package middleware

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// CORS 跨域中间件
func CORS() gin.HandlerFunc {
	cfg := config.Get().CORS

	corsCfg := cors.Config{
		AllowMethods:     cfg.Methods,
		AllowHeaders:     cfg.Headers,
		MaxAge:           time.Duration(cfg.MaxAge) * time.Second,
		AllowCredentials: true,
	}

	// gin-contrib/cors 不允许 AllowAllOrigins 与 AllowCredentials 同时启用；
	// 本项目使用 Bearer Token 而非跨域 Cookie，通配符场景关闭 Credentials 即可
	if slices.Contains(cfg.Origins, "*") {
		corsCfg.AllowAllOrigins = true
		corsCfg.AllowCredentials = false
	} else {
		corsCfg.AllowOriginFunc = func(origin string) bool {
			u, err := url.Parse(origin)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return false
			}
			for _, item := range cfg.Origins {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				// 配置含协议时按完整 Origin（scheme+host+port）精确匹配
				if strings.Contains(item, "://") {
					if strings.EqualFold(item, strings.TrimRight(origin, "/")) {
						return true
					}
					continue
				}
				// 兼容旧的 host 简写：仍要求解析出的 hostname 精确一致
				if strings.EqualFold(item, u.Hostname()) {
					return true
				}
			}
			return false
		}
	}

	return cors.New(corsCfg)
}
