package common

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/cache"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"

	"github.com/gin-gonic/gin"
)

// dependencyCheck 就绪检查项
type dependencyCheck struct {
	Name string
	Ping func(ctx context.Context) error
}

// readinessResult 单个依赖的就绪结果（不暴露底层错误细节）
type readinessResult struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
}

// HealthHandler 健康检查控制器
type HealthHandler struct {
	checks  []dependencyCheck
	timeout time.Duration
}

// NewHealthHandler 创建健康检查控制器实例
func NewHealthHandler() *HealthHandler {
	return &HealthHandler{
		checks: []dependencyCheck{
			{Name: "database", Ping: pingDatabase},
			{Name: "cache", Ping: func(ctx context.Context) error { return cache.Manager().Ping(ctx) }},
			{Name: "token", Ping: func(ctx context.Context) error { return token.Manager().Ping(ctx) }},
		},
		timeout: 2 * time.Second,
	}
}

// Readyz 就绪探针：并行校验数据库/缓存/令牌存储连通性，任一失败返回 HTTP 503
func (h *HealthHandler) Readyz(c *gin.Context) {
	timeout := h.timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()

	results := make([]readinessResult, len(h.checks))
	var wg sync.WaitGroup
	for i, check := range h.checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := check.Ping(ctx)
			results[i] = readinessResult{Name: check.Name, OK: err == nil}
			if err != nil {
				slog.WarnContext(ctx, "readyz dependency check failed", "component", "readyz", "dependency", check.Name, "error", err)
			}
		}()
	}
	wg.Wait()

	resp := httpx.Response{Code: 0, Message: "ok", Time: time.Now().Unix(), Data: results}
	for _, result := range results {
		if !result.OK {
			resp.Code = 1
			resp.Message = "服务未就绪"
			c.JSON(http.StatusServiceUnavailable, resp)
			return
		}
	}
	c.JSON(http.StatusOK, resp)
}

func pingDatabase(ctx context.Context) error {
	db := database.DB()
	if db == nil {
		return errors.New("database not initialized")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}
