package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interview/backend/internal/httpx"
)

// 回归：handler panic 必须被中间件兜住并回 500 JSON，而不是让连接半开。
func TestMiddlewareRecoversPanic(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/boom", func(http.ResponseWriter, *http.Request) {
		panic("kaboom")
	})
	ts := httptest.NewServer((&Server{}).withMiddleware(mux))
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/boom")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("panic 应回 500，实际 %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("panic 响应不是 JSON: %v", err)
	}
	if body["error"] != "Internal Server Error" {
		t.Fatalf("panic 响应体不符: %v", body)
	}
	if resp.Header.Get(RequestIDHeader) == "" {
		t.Fatal("panic 响应缺少 request id 头")
	}
}

// 回归：客户端自带的 request id 必须原样回写（跨服务串联日志用）。
func TestMiddlewareRequestIDPassthrough(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"ok": true})
	})
	ts := httptest.NewServer((&Server{}).withMiddleware(mux))
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/ok", nil)
	req.Header.Set(RequestIDHeader, "trace-abc-123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get(RequestIDHeader); got != "trace-abc-123" {
		t.Fatalf("request id 未透传，得到 %q", got)
	}
}

// 回归：recorder 包装必须透出 http.Flusher，否则 SSE 全部退化成一次性缓冲。
func TestMiddlewarePreservesFlusher(t *testing.T) {
	flushed := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		sse := httpx.NewSSEWriter(w)
		sse.Send("delta", map[string]any{"text": "hi"})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
			flushed <- struct{}{}
		}
	})
	ts := httptest.NewServer((&Server{}).withMiddleware(mux))
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/sse")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	select {
	case <-flushed:
	case <-time.After(2 * time.Second):
		t.Fatal("中间件包装后 ResponseWriter 丢失了 http.Flusher")
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("SSE Content-Type 不符: %q", ct)
	}
}

// 回归：healthz 必须真探数据库，且不泄露连接串里的用户名/密码。
func TestHealthzReportsDBState(t *testing.T) {
	srv, ts := newTestServer(t)

	code, body := doJSON(t, ts, http.MethodGet, "/healthz", nil)
	if code != http.StatusOK {
		t.Fatalf("数据库正常时 healthz 应 200，实际 %d: %v", code, body)
	}
	if body["db_ok"] != true || body["ok"] != true {
		t.Fatalf("healthz 未报告 db_ok: %v", body)
	}
	dsn, _ := body["db"].(string)
	if strings.Contains(dsn, "@") || strings.Contains(dsn, "interview:") {
		t.Fatalf("healthz 泄露了连接串凭据: %q", dsn)
	}

	// 关掉读池模拟数据库掉线：healthz 必须转 503，否则部署门禁全瞎。
	if err := srv.DB.Read.Close(); err != nil {
		t.Fatal(err)
	}
	code, body = doJSON(t, ts, http.MethodGet, "/healthz", nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("数据库掉线时 healthz 应 503，实际 %d: %v", code, body)
	}
	if body["db_ok"] != false || body["ok"] != false {
		t.Fatalf("healthz 未报告 db_ok=false: %v", body)
	}
	if body["db_error"] == nil {
		t.Fatalf("healthz 缺少 db_error: %v", body)
	}
}

// 回归：healthz 的探活必须有上限，不能跟着数据库一起挂住。
func TestHealthzPingTimeout(t *testing.T) {
	if healthzTimeout <= 0 || healthzTimeout > 5*1e9 {
		t.Fatalf("healthzTimeout 不合理: %v", healthzTimeout)
	}
	// 用已取消的 context 走一遍 Ping，确认错误路径不会 panic 且返回错误。
	srv, _ := newTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := srv.DB.Ping(ctx); err == nil {
		t.Fatal("已取消的 context 上 Ping 应返回错误")
	}
}
