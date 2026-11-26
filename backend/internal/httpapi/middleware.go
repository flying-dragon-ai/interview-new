package httpapi

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"

	"interview/backend/internal/httpx"
)

// RequestIDHeader 是请求 ID 的透传头（客户端可自带，服务端总是回写）。
const RequestIDHeader = "X-Request-Id"

// recorder 记录状态码与字节数，同时把 Flusher / Hijacker 原样透出。
// SSE 依赖 Flush、WebSocket 依赖 Hijack，包装器漏掉任一接口都会让长连接直接失效。
type recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Flush 透传 http.Flusher（SSE）。
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack 透传 http.Hijacker（WebSocket 升级）。
func (r *recorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("底层 ResponseWriter 不支持 Hijack")
	}
	return h.Hijack()
}

// Unwrap 让 http.ResponseController 能拿到底层 writer。
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req-unknown"
	}
	return hex.EncodeToString(b[:])
}
// withMiddleware 串起 requestID → panic 恢复 → 访问日志 → 指标计数。
func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		reqID := r.Header.Get(RequestIDHeader)
		if reqID == "" {
			reqID = newRequestID()
		}
		w.Header().Set(RequestIDHeader, reqID)

		rec := &recorder{ResponseWriter: w}
		defer func() {
			if p := recover(); p != nil {
				// http.Server 自己也会兜住 panic，但那样只有一行 stderr、没有请求上下文。
				// 这里显式恢复：记结构化日志 + 回 500，连接不留在半开状态。
				slog.Error("handler panic",
					"request_id", reqID,
					"method", r.Method,
					"path", r.URL.Path,
					"panic", p,
					"stack", string(debug.Stack()),
				)
				if rec.status == 0 {
					httpx.Err(rec, http.StatusInternalServerError, "Internal Server Error")
				}
			}
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			slog.Info("http",
				"request_id", reqID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"bytes", rec.bytes,
				"duration_ms", time.Since(start).Milliseconds(),
				"ip", httpx.ClientIP(r),
			)
			if s.Metrics != nil {
				s.Metrics.observe(r.Method, status, time.Since(start))
			}
		}()

		next.ServeHTTP(rec, r)
	})
}
