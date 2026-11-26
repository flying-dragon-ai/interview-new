package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// 回归：/metrics 必须暴露 Prometheus 文本格式，且含关键指标。
// 没有它，容量规划只能靠翻访问日志。
func TestMetricsEndpoint(t *testing.T) {
	_, ts := newTestServer(t)

	// 先打几个请求，让计数器有值。
	for _, path := range []string{"/healthz", "/api/avatars/presets", "/api/session"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/metrics 应 200，实际 %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Fatalf("Content-Type 不符: %q", ct)
	}

	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	body := b.String()

	for _, want := range []string{
		"interview_http_requests_total{",
		"interview_http_request_duration_seconds_sum{",
		"interview_http_request_duration_seconds_count{",
		"interview_http_inflight ",
		"interview_writer_committed_total ",
		"interview_writer_batches_total ",
		"interview_writer_dropped_total ",
		"interview_writer_pending ",
		"interview_realtime_active ",
		"interview_db_up 1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("/metrics 缺指标 %q\n---\n%s", want, body)
		}
	}

	// 刚才的请求必须被计入（GET 200）。
	if !strings.Contains(body, `method="GET",status="200"`) {
		t.Fatalf("/metrics 未记录 GET 200\n---\n%s", body)
	}
}

// 回归：/metrics 只接受 GET。
func TestMetricsMethodNotAllowed(t *testing.T) {
	_, ts := newTestServer(t)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/metrics", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /metrics 应 405，实际 %d", resp.StatusCode)
	}
}

// 回归：数据库掉线时 interview_db_up 必须转 0（与 healthz 的 503 同源）。
func TestMetricsReportsDBDown(t *testing.T) {
	srv, ts := newTestServer(t)
	if err := srv.DB.Read.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 8192)
	n, _ := resp.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "interview_db_up 0") {
		t.Fatalf("数据库掉线时 interview_db_up 应为 0\n---\n%s", string(buf[:n]))
	}
}

// 回归：计数器按 method+status 分桶，不能把 4xx 混进 2xx。
func TestMetricsBucketsByStatus(t *testing.T) {
	_, ts := newTestServer(t)

	// 一个 200，一个 400，一个 404。
	for _, path := range []string{"/healthz", "/api/session", "/api/sessions/999999999"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 16384)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])

	for _, want := range []string{
		`method="GET",status="200"`,
		`method="GET",status="400"`,
		`method="GET",status="404"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("缺分桶 %q\n---\n%s", want, body)
		}
	}
}
