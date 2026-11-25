package httpapi

import (
	"net/http"
	"strconv"

	"interview/backend/internal/httpx"
	"interview/backend/internal/llmroute"
)

// handleLLM /api/llm：方法、参数、限流、配置门控后分发 action。
func (s *Server) handleLLM(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	body := httpx.ReadBodyJSON(r)
	action, ok := body["action"].(string)
	if !ok || action == "" {
		httpx.Err(w, 400, "缺少 action 字段")
		return
	}
	payload := llmroute.ReadPayload(body["payload"])
	if payload == nil {
		httpx.Err(w, 400, "缺少 payload 字段")
		return
	}
	sessionKey := ""
	if f, ok := bodyFloat(body, "session_id"); ok && f != 0 {
		sessionKey = strconv.FormatInt(int64(f), 10)
	}
	limit := s.Limiter.Check(httpx.ClientIP(r), sessionKey, 0)
	if !limit.Allowed {
		httpx.JSON(w, 429, map[string]any{
			"error": "rate_limited", "reason": limit.Reason, "retry_after_ms": limit.RetryAfterMs,
		})
		return
	}
	if !s.LLM.IsConfigured() {
		httpx.JSON(w, 500, map[string]any{"error": "LLM_NOT_CONFIGURED", "message": "服务端未配置 DEEPSEEK_API_KEY"})
		return
	}
	stream := body["stream"] == true
	s.Route.Dispatch(r.Context(), w, r, action, payload, stream)
}
