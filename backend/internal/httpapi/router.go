// Package httpapi 是全部后端 API 的路由与 handler。
// 契约与 api/*.ts 逐条对齐（路径、方法、状态码、JSON 形状），前端零改动。
package httpapi

import (
	"net/http"
	"regexp"

	"interview/backend/internal/config"
	"interview/backend/internal/db"
	"interview/backend/internal/hot"
	"interview/backend/internal/httpx"
	"interview/backend/internal/llm"
	"interview/backend/internal/llmroute"
	"interview/backend/internal/realtime"
	"interview/backend/internal/store"
	"interview/backend/internal/writer"
)

// Server 聚合全部依赖。
type Server struct {
	Config   *config.Store
	DB       *db.DB
	Store    *store.Store
	Writer   *writer.Writer
	Limiter  *hot.Limiter
	Quota    *hot.Quota
	LLM      *llm.Client
	Route    *llmroute.Service
	Realtime *realtime.Proxy
	WebUI    http.Handler // embed 的静态资源 + SPA 兜底
}

var walletRe = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// Routes 构建路由表。
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", s.handleHealthz)

	mux.HandleFunc("/api/llm", s.handleLLM)
	mux.HandleFunc("/api/asr", s.handleASR)
	mux.HandleFunc("/api/asr-token", s.handleASRToken)
	mux.HandleFunc("/api/tts", s.handleTTS)
	mux.HandleFunc("/api/tts-token", s.handleTTSToken)
	mux.HandleFunc("/api/realtime-token", s.handleRealtimeToken)
	mux.HandleFunc("/api/realtime", s.Realtime.Handle)

	mux.HandleFunc("/api/session", s.handleSession)
	mux.HandleFunc("/api/sessions/", s.handleSessions)
	mux.HandleFunc("/api/message", s.handleMessage)
	mux.HandleFunc("/api/events", s.handleEvents)
	mux.HandleFunc("/api/feedback", s.handleFeedback)
	mux.HandleFunc("/api/avatars", s.handleAvatars)
	mux.HandleFunc("/api/avatars/presets", s.handleAvatars)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/pay", s.handlePay)
	mux.HandleFunc("/api/agent/interview", s.handlePay)

	// 静态资源 + SPA 兜底（embed.FS）。
	if s.WebUI != nil {
		mux.Handle("/", s.WebUI)
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			httpx.Err(w, 404, "Not found")
		})
	}
	return mux
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	committed, batches, dropped := s.Writer.Stats()
	httpx.JSON(w, 200, map[string]any{
		"ok":               true,
		"db":               s.DB.Path(),
		"realtime_active":  s.Realtime.Active(),
		"writer_committed": committed,
		"writer_batches":   batches,
		"writer_dropped":   dropped,
		"writer_pending":   s.Writer.Pending(),
	})
}

// getenv 读当前配置快照。
func (s *Server) getenv(key string) string { return s.Config.Load().Get(key) }

func methodNotAllowed(w http.ResponseWriter) {
	httpx.Err(w, 405, "Method not allowed")
}
