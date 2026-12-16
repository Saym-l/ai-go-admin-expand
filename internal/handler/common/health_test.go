package common

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type readinessBody struct {
	Code    int               `json:"code"`
	Message string            `json:"message"`
	Data    []readinessResult `json:"data"`
}

func newHealthTestRouter(h *HealthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/readyz", h.Readyz)
	return r
}

func TestReadyzAllOK(t *testing.T) {
	h := &HealthHandler{
		timeout: time.Second,
		checks: []dependencyCheck{
			{Name: "database", Ping: func(context.Context) error { return nil }},
			{Name: "cache", Ping: func(context.Context) error { return nil }},
			{Name: "token", Ping: func(context.Context) error { return nil }},
		},
	}
	w := httptest.NewRecorder()
	newHealthTestRouter(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, 期望 200, body = %s", w.Code, w.Body.String())
	}
	var body readinessBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	if body.Code != 0 || len(body.Data) != 3 {
		t.Fatalf("响应 = %+v, 期望 code=0 且 3 项检查", body)
	}
	for _, item := range body.Data {
		if !item.OK {
			t.Fatalf("检查项 %s 应通过", item.Name)
		}
	}
}

func TestReadyzDependencyFailed(t *testing.T) {
	h := &HealthHandler{
		timeout: time.Second,
		checks: []dependencyCheck{
			{Name: "database", Ping: func(context.Context) error { return nil }},
			{Name: "cache", Ping: func(context.Context) error { return errors.New("connection refused") }},
		},
	}
	w := httptest.NewRecorder()
	newHealthTestRouter(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, 期望 503", w.Code)
	}
	if strings.Contains(w.Body.String(), "connection refused") {
		t.Fatalf("响应不应暴露底层错误细节: %s", w.Body.String())
	}
	var body readinessBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	if body.Code != 1 || len(body.Data) != 2 {
		t.Fatalf("响应 = %+v, 期望 code=1 且 2 项检查", body)
	}
	for _, item := range body.Data {
		if item.Name == "cache" && item.OK {
			t.Fatal("cache 检查应失败")
		}
		if item.Name == "database" && !item.OK {
			t.Fatal("database 检查应通过")
		}
	}
}

func TestReadyzTimeout(t *testing.T) {
	h := &HealthHandler{
		timeout: 20 * time.Millisecond,
		checks: []dependencyCheck{
			{Name: "database", Ping: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			}},
		},
	}
	w := httptest.NewRecorder()
	newHealthTestRouter(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, 期望 503", w.Code)
	}
}
