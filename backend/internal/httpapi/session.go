package httpapi

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"interview/backend/internal/data"
	"interview/backend/internal/httpx"
	"interview/backend/internal/llmroute"
	"interview/backend/internal/store"
)

func bodyString(body map[string]any, key string) string {
	if s, ok := body[key].(string); ok {
		return s
	}
	return ""
}

func bodyFloat(body map[string]any, key string) (float64, bool) {
	f, ok := body[key].(float64)
	return f, ok
}

// handleSession /api/session：列表 / 创建 / 更新状态 / 删除 / 详情。
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch r.Method {
	case http.MethodGet:
		if q.Get("session_id") == "" {
			// 隐私门禁：拒绝无条件全表列举。
			if wallet := q.Get("wallet_address"); wallet != "" {
				addr := strings.ToLower(wallet)
				if !walletRe.MatchString(addr) {
					httpx.Err(w, 400, "wallet_address 格式非法（应为 0x + 40 位十六进制）")
					return
				}
				rows, err := s.Store.ListSessions(r.Context(), "wallet_address", addr)
				if err != nil {
					httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
					return
				}
				httpx.JSON(w, 200, rows)
				return
			}
			if uid := q.Get("user_id"); uid != "" {
				n, err := strconv.ParseInt(uid, 10, 64)
				if err != nil {
					httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
					return
				}
				rows, err := s.Store.ListSessions(r.Context(), "user_id", n)
				if err != nil {
					httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
					return
				}
				httpx.JSON(w, 200, rows)
				return
			}
			httpx.Err(w, 400, "必须提供 wallet_address 或 user_id 过滤条件")
			return
		}
		id, err := strconv.ParseInt(q.Get("session_id"), 10, 64)
		if err != nil || id <= 0 {
			httpx.Err(w, 400, "session_id 非法")
			return
		}
		row, err := s.Store.GetSession(r.Context(), id)
		if err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, row) // 不存在 → 200 null（与 TS 一致）
		return

	case http.MethodPost:
		body := httpx.ReadBodyJSON(r)
		company, jobTitle, topic := bodyString(body, "company"), bodyString(body, "job_title"), bodyString(body, "topic")
		if company == "" || jobTitle == "" || topic == "" {
			httpx.Err(w, 400, "company / job_title / topic 必填")
			return
		}
		var wallet *string
		if v, ok := body["wallet_address"]; ok && v != nil && v != "" {
			raw, _ := v.(string)
			if !walletRe.MatchString(raw) {
				httpx.Err(w, 400, "wallet_address 格式非法（应为 0x + 40 位十六进制）")
				return
			}
			addr := strings.ToLower(raw)
			wallet = &addr
		}
		var roleIDs []string
		if arr, ok := body["roles"].([]any); ok {
			for _, v := range arr {
				if str, ok := v.(string); ok {
					roleIDs = append(roleIDs, str)
				}
			}
		}
		roles := data.ResolveRoleCards(roleIDs)
		topicType := bodyString(body, "topic_type")
		if topicType == "" {
			topicType = "business_case"
		}
		format := "lgd"
		if bodyString(body, "format") == "panel" {
			format = "panel"
		}
		in := store.CreateSessionInput{
			Company: company, JobTitle: jobTitle, Topic: topic, TopicType: topicType,
			Roles: roles, VoiceEnabled: body["voice_enabled"] == true, CameraEnabled: body["camera_enabled"] == true,
			WalletAddress: wallet, Format: format,
		}
		if f, ok := bodyFloat(body, "user_id"); ok && f != 0 {
			n := int64(f)
			in.UserID = &n
		}
		row, err := s.Store.CreateSession(r.Context(), in)
		if err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, row)
		return

	case http.MethodPut:
		body := httpx.ReadBodyJSON(r)
		f, ok := bodyFloat(body, "session_id")
		status := bodyString(body, "status")
		if !ok || f == 0 || status == "" {
			httpx.Err(w, 400, "session_id 与 status 必填")
			return
		}
		row, err := s.Store.UpdateSessionStatus(r.Context(), int64(f), status)
		if err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, row)
		return

	case http.MethodDelete:
		body := httpx.ReadBodyJSON(r)
		idStr := q.Get("session_id")
		if f, ok := bodyFloat(body, "session_id"); ok {
			idStr = strconv.FormatInt(int64(f), 10)
		}
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id == 0 {
			httpx.Err(w, 400, "session_id 必填")
			return
		}
		if err := s.Store.DeleteSessionCascade(r.Context(), id); err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, map[string]any{"deleted": id})
		return
	}
	methodNotAllowed(w)
}

var sessionRouteRe = regexp.MustCompile(`^(\d+)(?:/(analyze|report|visual))?/?$`)

// handleSessions /api/sessions/{id}[/analyze|/report|/visual]。
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	route := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	m := sessionRouteRe.FindStringSubmatch(route)
	if m == nil {
		httpx.Err(w, 404, "Not found")
		return
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	action := m[2]
	switch action {
	case "":
		s.handleSessionByID(w, r, id)
	case "analyze":
		s.handleSessionAnalyze(w, r, id)
	case "report":
		s.handleSessionReport(w, r, id)
	case "visual":
		s.handleSessionVisual(w, r, id)
	}
}

func (s *Server) handleSessionByID(w http.ResponseWriter, r *http.Request, id int64) {
	switch r.Method {
	case http.MethodGet:
		row, err := s.Store.GetSession(r.Context(), id)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		if row == nil {
			httpx.Err(w, 404, "会话不存在")
			return
		}
		httpx.JSON(w, 200, row)
	case http.MethodDelete:
		if err := s.Store.DeleteSessionCascade(r.Context(), id); err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		httpx.JSON(w, 200, map[string]any{"deleted": id})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleSessionAnalyze(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	report, persisted, err := llmroute.AnalyzeSession(r.Context(), s.Store, s.Route, id)
	if err != nil {
		if err == llmroute.ErrSessionNotFound {
			httpx.Err(w, 404, "会话不存在")
			return
		}
		httpx.JSON(w, 500, map[string]any{"error": "分析失败", "code": "ANALYZE_FAILED"})
		return
	}
	// {...report, persisted}
	raw, _ := marshalReportWithPersisted(report, persisted)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}

func (s *Server) handleSessionReport(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	row, err := s.Store.LatestReport(r.Context(), id)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	if row == nil {
		httpx.Err(w, 404, "报告不存在")
		return
	}
	httpx.JSON(w, 200, row)
}
