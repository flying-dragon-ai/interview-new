package httpapi

import (
	"net/http"
	"strconv"

	"interview/backend/internal/httpx"
	"interview/backend/internal/store"
)

// handleFeedback /api/feedback：报告落库 / 查询（reports 表）。
func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		body := httpx.ReadBodyJSON(r)
		sid, ok := bodyFloat(body, "session_id")
		if !ok || sid == 0 {
			httpx.Err(w, 400, "session_id 必填")
			return
		}
		dims := body["dimension_scores"]
		if dims == nil {
			dims = map[string]any{}
		}
		evidence := body["evidence_pool"]
		if evidence == nil {
			evidence = []any{}
		}
		suggestions := body["suggestions"]
		if suggestions == nil {
			suggestions = []any{}
		}
		var overall *float64
		if f, ok := bodyFloat(body, "overall_score"); ok {
			overall = &f
		}
		var timing, structural, interruption *string
		if v, ok := body["timing"].(string); ok {
			timing = &v
		}
		if v, ok := body["structural_contribution"].(string); ok {
			structural = &v
		}
		if v, ok := body["interruption_handling"].(string); ok {
			interruption = &v
		}
		var voiceShare *float64
		if f, ok := bodyFloat(body, "voice_share"); ok {
			voiceShare = &f
		}
		row, err := s.Store.InsertReport(r.Context(), int64(sid), overall,
			store.JSONOf(dims), store.JSONOf(evidence), store.JSONOf(suggestions),
			timing, voiceShare, structural, interruption)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		httpx.JSON(w, 200, row)
	case http.MethodGet:
		sid := r.URL.Query().Get("session_id")
		if sid == "" {
			httpx.Err(w, 400, "必须提供 session_id")
			return
		}
		n, _ := strconv.ParseInt(sid, 10, 64)
		row, err := s.Store.LatestReport(r.Context(), n)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		httpx.JSON(w, 200, row) // 无报告 → 200 null（与 TS 一致）
	default:
		methodNotAllowed(w)
	}
}
