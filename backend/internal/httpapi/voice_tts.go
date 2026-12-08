package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"interview/backend/internal/httpx"
	"interview/backend/internal/stepfun"
)

func (s *Server) handleTTSToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	key := s.stepfunKey()
	if key == "" {
		httpx.JSON(w, 503, map[string]any{
			"error":    "STEPFUN_NOT_CONFIGURED",
			"message":  "服务端未配置 STEPFUN_API_KEY，语音合成不可用，将降级为文字/浏览器语音",
			"fallback": "webspeech",
		})
		return
	}
	body := httpx.ReadBodyJSON(r)
	voiceID, _ := body["voice_id"].(string)
	extra := map[string]string{}
	if voiceID != "" {
		extra["voice_id"] = voiceID
	}
	issued, err := stepfun.IssueToken(key, "tts", extra)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	var voice any
	if voiceID != "" {
		voice = voiceID
	}
	ttsEndpoint, ttsModel := stepfun.TTSTarget(s.getenv)
	httpx.JSON(w, 200, map[string]any{
		"token": issued.Token, "expires_in": issued.ExpiresIn, "expires_at": issued.ExpiresAt,
		"endpoint": ttsEndpoint, "model": ttsModel, "voice_id": voice,
	})
}

// handleTTS /api/tts：文本 → StepFun TTS（PCM 24kHz s16le base64）SSE 透传。
func (s *Server) handleTTS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	key := s.stepfunKey()
	if key == "" {
		httpx.JSON(w, 503, map[string]any{
			"error":    "STEPFUN_NOT_CONFIGURED",
			"message":  "服务端未配置 STEPFUN_API_KEY，语音合成不可用，将降级为浏览器语音/文字",
			"fallback": "webspeech-tts",
		})
		return
	}
	ttsEndpoint, ttsModel := stepfun.TTSTarget(s.getenv)
	body := httpx.ReadBodyJSON(r)
	text := strings.TrimSpace(bodyString(body, "text"))
	voiceID := strings.TrimSpace(bodyString(body, "voice_id"))
	if text == "" || voiceID == "" {
		httpx.Err(w, 400, "text 与 voice_id 必填")
		return
	}
	if len([]rune(text)) > 1000 {
		httpx.Err(w, 400, "text 超过 1000 字上限（"+ttsModel+"）")
		return
	}
	sessionKey := ""
	if f, ok := bodyFloat(body, "session_id"); ok && f != 0 {
		sessionKey = jsonIntString(int64(f))
	}
	if limit := s.Limiter.Check(httpx.ClientIP(r), sessionKey, 0); !limit.Allowed {
		httpx.JSON(w, 429, map[string]any{"error": "rate_limited", "reason": limit.Reason, "retry_after_ms": limit.RetryAfterMs})
		return
	}
	rate := 1.0
	if f, ok := bodyFloat(body, "rate"); ok && !math.IsNaN(f) {
		rate = math.Min(2, math.Max(0.5, f))
	}
	upstream := map[string]any{
		"model": ttsModel, "input": text, "voice": voiceID,
		"response_format": "pcm", "sample_rate": 24000, "speed": rate, "stream_format": "sse",
	}
	if ins := strings.TrimSpace(bodyString(body, "instruction")); ins != "" {
		r := []rune(ins)
		if len(r) > 500 {
			ins = string(r[:500])
		}
		upstream["instruction"] = ins
	}
	raw, _ := json.Marshal(upstream)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, ttsEndpoint, bytes.NewReader(raw))
	if err != nil {
		httpx.JSON(w, 502, map[string]any{"error": "TTS_UPSTREAM_UNREACHABLE", "message": err.Error()})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		httpx.JSON(w, 502, map[string]any{"error": "TTS_UPSTREAM_UNREACHABLE", "message": err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, 4000))
		msg := strings.TrimSpace(string(text))
		if msg == "" {
			msg = "HTTP " + resp.Status
		}
		httpx.JSON(w, 502, map[string]any{"error": "TTS_UPSTREAM_FAILED", "message": msg})
		return
	}
	sse := httpx.NewSSEWriter(w)
	err = pipeUpstreamSSE(resp.Body, func(payload string) {
		var data struct {
			Type    string `json:"type"`
			Audio   string `json:"audio"`
			Message string `json:"message"`
		}
		if json.Unmarshal([]byte(payload), &data) != nil {
			return
		}
		switch data.Type {
		case "speech.audio.delta":
			if data.Audio != "" {
				sse.Send("delta", map[string]any{"audio": data.Audio})
			}
		case "speech.audio.done":
			sse.Send("done", map[string]any{})
		case "speech.audio.error":
			msg := data.Message
			if msg == "" {
				msg = "TTS 上游错误"
			}
			sse.Send("error", map[string]any{"message": msg})
		}
	})
	if err != nil {
		sse.Send("error", map[string]any{"message": err.Error()})
	}
	sse.Close()
}

// handleRealtimeToken POST /api/realtime-token：签发 Realtime 短时凭证。
func (s *Server) handleRealtimeToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	key := s.stepfunKey()
	if key == "" {
		httpx.JSON(w, 503, map[string]any{
			"error":    "STEPFUN_NOT_CONFIGURED",
			"message":  "服务端未配置 STEPFUN_API_KEY，实时语音不可用，将降级为按键说话/手动输入",
			"fallback": "push-to-talk",
		})
		return
	}
	issued, err := stepfun.IssueToken(key, "realtime", nil)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	endpoint, model := stepfun.RealtimeTarget(s.getenv)
	payload := map[string]any{
		"token": issued.Token, "expires_in": issued.ExpiresIn, "expires_at": issued.ExpiresAt,
		"endpoint": endpoint, "model": model,
	}
	// 同源 WS 升级在部分 Firefox / 网络组合下会被重置（1006）；生产下发
	// 8443 的 HTTP/1.1-only 备用入口，前端只在握手失败后切换。未配置时保持同源，不影响本地开发。
	if raw := strings.TrimSpace(s.getenv("REALTIME_WS_PORT")); raw != "" {
		if port, err := strconv.Atoi(raw); err == nil && port > 0 && port <= 65535 {
			payload["ws_port"] = port
		}
	}
	httpx.JSON(w, 200, payload)
}
