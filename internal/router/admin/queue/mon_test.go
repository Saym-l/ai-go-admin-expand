package queue

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsSameOriginWrite(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		host    string
		headers map[string]string
		want    bool
	}{
		{"GET always allowed", http.MethodGet, "admin.example.com", nil, true},
		{"POST same-origin header", http.MethodPost, "admin.example.com", map[string]string{"Sec-Fetch-Site": "same-origin"}, true},
		{"POST cross-site rejected", http.MethodPost, "admin.example.com", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.com"}, false},
		{"DELETE same origin", http.MethodDelete, "admin.example.com:8080", map[string]string{"Origin": "https://admin.example.com:8080"}, true},
		{"DELETE cross origin", http.MethodDelete, "admin.example.com", map[string]string{"Origin": "https://sub.admin.example.com"}, false},
		{"POST same referer", http.MethodPost, "admin.example.com", map[string]string{"Referer": "https://admin.example.com/admin/queue/mon/"}, true},
		{"POST no origin/referer/sfs rejected", http.MethodPost, "admin.example.com", nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://"+tc.host+"/admin/queue/mon/api/queues/default", nil)
			req.Host = tc.host
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if got := isSameOriginWrite(req); got != tc.want {
				t.Fatalf("isSameOriginWrite = %v, 期望 %v", got, tc.want)
			}
		})
	}
}

func TestWantsHTMLPage(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		accept string
		want   bool
	}{
		{"root html page", http.MethodGet, "/admin/queue/mon/", "text/html,application/xhtml+xml", true},
		{"spa subroute", http.MethodGet, "/admin/queue/mon/queues/default", "text/html", true},
		{"api request", http.MethodGet, "/admin/queue/mon/api/queues", "application/json", false},
		{"js asset", http.MethodGet, "/admin/queue/mon/static/js/main.js", "*/*", false},
		{"css asset", http.MethodGet, "/admin/queue/mon/static/css/app.css", "text/css,*/*;q=0.1", false},
		{"post request", http.MethodPost, "/admin/queue/mon/", "text/html", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			if got := wantsHTMLPage(req); got != tc.want {
				t.Fatalf("wantsHTMLPage = %v, 期望 %v", got, tc.want)
			}
		})
	}
}

func TestLocalizeHTML(t *testing.T) {
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Content-Type", "application/javascript")
			w.Header().Set("ETag", `"js-etag"`)
			_, _ = w.Write([]byte("console.log('ok')"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("ETag", `"html-etag"`)
		_, _ = w.Write([]byte("<html><head><title>Asynq</title></head><body>ok</body></html>"))
	})

	h := localizeHTML(upstream)

	// HTML 页面应注入脚本并移除失真的 ETag
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/queue/mon/", nil))
	if !strings.Contains(rec.Body.String(), "<script>") || !strings.Contains(rec.Body.String(), "队列监控") {
		t.Fatal("HTML 页面未正确注入汉化脚本")
	}
	if rec.Header().Get("ETag") != "" {
		t.Fatalf("修改后的 HTML 应移除 ETag，实际 = %q", rec.Header().Get("ETag"))
	}

	// 静态资源应直通且保留 ETag
	recJS := httptest.NewRecorder()
	h.ServeHTTP(recJS, httptest.NewRequest(http.MethodGet, "/admin/queue/mon/app.js", nil))
	if recJS.Body.String() != "console.log('ok')" || recJS.Header().Get("ETag") != `"js-etag"` {
		t.Fatalf("静态资源未原样直通: body=%q etag=%q", recJS.Body.String(), recJS.Header().Get("ETag"))
	}
}

func TestZhCNJSSafetyInvariants(t *testing.T) {
	if strings.Contains(strings.ToLower(zhCNJS), "</script>") {
		t.Fatal("zh_cn.js 不得包含 </script> 字面量，否则会截断内联脚本")
	}
	if !strings.Contains(zhCNJS, "hasOwn.call(EXACT") {
		t.Fatal("zh_cn.js 应使用 hasOwnProperty 检查 EXACT，避免原型链属性污染")
	}
}
