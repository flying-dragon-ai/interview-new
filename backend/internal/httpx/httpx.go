// Package httpx 提供 HTTP/SSE 基础设施：客户端 IP、常数时间令牌比较、SSE 写入器。
package httpx

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strings"
)

// ClientIP 取 x-forwarded-for 首段，回落 RemoteAddr。
func ClientIP(r *http.Request) string {
	fwd := r.Header.Get("X-Forwarded-For")
	if fwd != "" {
		return strings.TrimSpace(strings.SplitN(fwd, ",", 2)[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// TokenEquals 常数时间令牌比较（长度不等直接 false）。
func TokenEquals(provided, expected string) bool {
	if len(provided) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

// IsPrivateAddress 判定本机/内网地址（设置页写保护用）。
func IsPrivateAddress(ip string) bool {
	addr := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(ip), "::ffff:"))
	if addr == "" {
		return false
	}
	if addr == "127.0.0.1" || addr == "::1" || addr == "localhost" {
		return true
	}
	parsed := net.ParseIP(addr)
	if parsed == nil {
		return false
	}
	if parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsLinkLocalUnicast() {
		return true
	}
	return false
}

// JSON 写 JSON 响应。
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Err 写 {"error": msg}。
func Err(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]any{"error": msg})
}

// SSEWriter 是 text/event-stream 写入器。
type SSEWriter struct {
	w      http.ResponseWriter
	flush  http.Flusher
	closed bool
	// buf 复用事件拼装缓冲，避免每条事件重新分配
	buf []byte
}

// NewSSEWriter 写 SSE 头并返回写入器。
func NewSSEWriter(w http.ResponseWriter) *SSEWriter {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	f, _ := w.(http.Flusher)
	return &SSEWriter{w: w, flush: f}
}

// Send 发一条事件；写失败即标记关闭。
// Send 发一条事件；写失败即标记关闭。
//
// 不用 fmt.Fprintf：格式化动词走反射，一条事件要 12 次分配。
// 这里手工拼一个复用缓冲，一次 Write 出去，只剩 json.Marshal 和缓冲本身两次分配。
// SSE 是每个增量一条，一场群面 2000 条，省下来的分配直接体现在 GC 上。
func (s *SSEWriter) Send(event string, data any) {
	if s.closed {
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	buf := s.buf[:0]
	buf = append(buf, "event: "...)
	buf = append(buf, event...)
	buf = append(buf, "\ndata: "...)
	buf = append(buf, raw...)
	buf = append(buf, "\n\n"...)
	s.buf = buf
	if _, err := s.w.Write(buf); err != nil {
		s.closed = true
		return
	}
	if s.flush != nil {
		s.flush.Flush()
	}
}

// Closed 报告写入器是否已关闭。
func (s *SSEWriter) Closed() bool { return s.closed }

// Close 结束响应。
func (s *SSEWriter) Close() { s.closed = true }

// ReadBodyJSON 解析请求体为 map（空体/非法体返回空 map，对齐 TS jsonBody 容错）。
func ReadBodyJSON(r *http.Request) map[string]any {
	out := make(map[string]any)
	if r.Body == nil {
		return out
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 32<<20))
	var v any
	if err := dec.Decode(&v); err != nil {
		return out
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return out
}
