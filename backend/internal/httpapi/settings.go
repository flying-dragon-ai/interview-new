package httpapi

import (
	"net/http"
	"strings"

	"interview/backend/internal/config"
	"interview/backend/internal/httpx"
	"interview/backend/internal/llm"
)

// settingsAuth 写保护：配了 SETTINGS_ADMIN_TOKEN 必须带头；没配只允许本机/内网。
func (s *Server) settingsAuth(r *http.Request) (bool, string) {
	expected := strings.TrimSpace(s.getenv("SETTINGS_ADMIN_TOKEN"))
	if expected != "" {
		provided := strings.TrimSpace(r.Header.Get("x-admin-token"))
		if httpx.TokenEquals(provided, expected) {
			return true, ""
		}
		return false, "令牌不正确（SETTINGS_ADMIN_TOKEN）"
	}
	if httpx.IsPrivateAddress(httpx.ClientIP(r)) {
		return true, ""
	}
	return false, "未设置 SETTINGS_ADMIN_TOKEN 时只允许本机 / 内网地址访问设置接口"
}

// handleSettings /api/settings：配置分组/状态、保存、导入模型/探活。
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	action := strings.TrimSpace(r.URL.Query().Get("action"))
	authOK, authReason := s.settingsAuth(r)

	switch r.Method {
	case http.MethodGet:
		var authReasonAny any
		if authReason != "" {
			authReasonAny = authReason
		}
		httpx.JSON(w, 200, map[string]any{
			"writable":      true,
			"reason":        nil,
			"authorized":    authOK,
			"authReason":    authReasonAny,
			"tokenRequired": strings.TrimSpace(s.getenv("SETTINGS_ADMIN_TOKEN")) != "",
			"configFile":    s.Config.FilePath(),
			"groups":        config.Groups,
			"entries":       s.Config.Entries(authOK),
		})
		return
	case http.MethodPost:
	default:
		methodNotAllowed(w)
		return
	}

	if !authOK {
		httpx.JSON(w, 403, map[string]any{"error": "FORBIDDEN", "message": authReason})
		return
	}

	body := httpx.ReadBodyJSON(r)

	// 纯读动作：一次上游 GET /models，不写盘。
	if action == "list-models" || action == "test-llm" {
		input := llm.ListModelsInput{
			BaseURL:  bodyString(body, "baseUrl"),
			APIKey:   bodyString(body, "apiKey"),
			Provider: bodyString(body, "provider"),
		}
		result := s.LLM.ListModels(r.Context(), input)
		if action == "list-models" {
			httpx.JSON(w, 200, result)
			return
		}
		model := strings.TrimSpace(s.getenv("DEEPSEEK_MODEL"))
		if model == "" {
			model = "deepseek-chat"
		}
		var modelAvailable any
		models := result.Models
		if len(models) > 0 {
			found := false
			for _, m := range models {
				if m == model {
					found = true
					break
				}
			}
			modelAvailable = found
		}
		if len(models) > 50 {
			models = models[:50]
		}
		out := map[string]any{
			"ok": result.OK, "latencyMs": result.LatencyMs, "baseUrl": result.BaseURL,
			"model": model, "modelAvailable": modelAvailable, "models": models,
		}
		if result.Status != 0 {
			out["status"] = result.Status
		}
		if result.Error != "" {
			out["error"] = result.Error
		}
		httpx.JSON(w, 200, out)
		return
	}

	values, ok := body["values"].(map[string]any)
	if !ok {
		httpx.JSON(w, 400, map[string]any{"error": "BAD_REQUEST", "message": "body.values 必须是对象"})
		return
	}
	patch := make(map[string]string)
	for k, v := range values {
		if str, ok := v.(string); ok {
			patch[k] = str
		}
	}
	result, err := s.Config.Save(patch)
	if err != nil {
		httpx.JSON(w, 500, map[string]any{"error": "SETTINGS_ERROR", "message": err.Error()})
		return
	}
	httpx.JSON(w, 200, map[string]any{
		"ok": true, "changed": result.Changed, "entries": s.Config.Entries(true),
	})
}
