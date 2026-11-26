package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// metrics 是进程内计数器集合，按 Prometheus 文本格式暴露在 /metrics。
// 不引第三方库：需要的指标就这几个，手写比拉一个依赖更省。
type metrics struct {
	mu       sync.RWMutex
	requests map[string]*atomic.Int64 // "METHOD|STATUS" → 计数
	duration map[string]*atomic.Int64 // "METHOD|STATUS" → 累计纳秒
	inflight atomic.Int64
}

func newMetrics() *metrics {
	return &metrics{
		requests: make(map[string]*atomic.Int64),
		duration: make(map[string]*atomic.Int64),
	}
}

func (m *metrics) counter(method string, status int) (*atomic.Int64, *atomic.Int64) {
	key := fmt.Sprintf("%s|%d", method, status)
	m.mu.RLock()
	c, d := m.requests[key], m.duration[key]
	m.mu.RUnlock()
	if c != nil {
		return c, d
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.requests[key]; ok {
		return c, m.duration[key]
	}
	c = &atomic.Int64{}
	d = &atomic.Int64{}
	m.requests[key] = c
	m.duration[key] = d
	return c, d
}

func (m *metrics) observe(method string, status int, d time.Duration) {
	c, dur := m.counter(method, status)
	c.Add(1)
	dur.Add(int64(d))
}

// writeProm 输出 Prometheus 文本格式（text/plain; version=0.0.4）。
func (m *metrics) writeProm(w http.ResponseWriter, extra func() []string) {
	var b strings.Builder

	b.WriteString("# HELP interview_http_requests_total HTTP 请求总数（按方法与状态码）。\n")
	b.WriteString("# TYPE interview_http_requests_total counter\n")
	b.WriteString("# HELP interview_http_request_duration_seconds_sum 请求耗时累计（秒）。\n")
	b.WriteString("# TYPE interview_http_request_duration_seconds_sum counter\n")
	b.WriteString("# HELP interview_http_request_duration_seconds_count 请求数（与 requests_total 同源）。\n")
	b.WriteString("# TYPE interview_http_request_duration_seconds_count counter\n")
	b.WriteString("# HELP interview_http_inflight 当前在途请求数。\n")
	b.WriteString("# TYPE interview_http_inflight gauge\n")

	m.mu.RLock()
	keys := make([]string, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	type row struct {
		method, status string
		count, nanos   int64
	}
	rows := make([]row, 0, len(keys))
	for _, k := range keys {
		parts := strings.SplitN(k, "|", 2)
		rows = append(rows, row{
			method: parts[0], status: parts[1],
			count: m.requests[k].Load(), nanos: m.duration[k].Load(),
		})
	}
	m.mu.RUnlock()

	for _, r := range rows {
		labels := fmt.Sprintf(`method=%q,status=%q`, r.method, r.status)
		fmt.Fprintf(&b, "interview_http_requests_total{%s} %d\n", labels, r.count)
		fmt.Fprintf(&b, "interview_http_request_duration_seconds_sum{%s} %.6f\n", labels, float64(r.nanos)/1e9)
		fmt.Fprintf(&b, "interview_http_request_duration_seconds_count{%s} %d\n", labels, r.count)
	}
	fmt.Fprintf(&b, "interview_http_inflight %d\n", m.inflight.Load())

	if extra != nil {
		for _, line := range extra() {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// handleMetrics 暴露 /metrics。与 healthz 一样不鉴权：
// 只含计数与耗时，不含任何业务数据或凭据。
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	s.Metrics.writeProm(w, func() []string {
		committed, batches, dropped := s.Writer.Stats()
		dbUp := 1
		if err := s.DB.Ping(r.Context()); err != nil {
			dbUp = 0
		}
		return []string{
			"# HELP interview_writer_committed_total 组提交已落盘事件数。",
			"# TYPE interview_writer_committed_total counter",
			fmt.Sprintf("interview_writer_committed_total %d", committed),
			"# HELP interview_writer_batches_total 组提交批次数。",
			"# TYPE interview_writer_batches_total counter",
			fmt.Sprintf("interview_writer_batches_total %d", batches),
			"# HELP interview_writer_dropped_total 队列满被丢弃的事件数（应为 0）。",
			"# TYPE interview_writer_dropped_total counter",
			fmt.Sprintf("interview_writer_dropped_total %d", dropped),
			"# HELP interview_writer_pending 队列中待提交事件数。",
			"# TYPE interview_writer_pending gauge",
			fmt.Sprintf("interview_writer_pending %d", s.Writer.Pending()),
			"# HELP interview_realtime_active 当前活跃的 realtime WSS 代理连接数。",
			"# TYPE interview_realtime_active gauge",
			fmt.Sprintf("interview_realtime_active %d", s.Realtime.Active()),
			"# HELP interview_db_up 数据库探活（1=可用，0=不可用）。",
			"# TYPE interview_db_up gauge",
			fmt.Sprintf("interview_db_up %d", dbUp),
		}
	})
}

