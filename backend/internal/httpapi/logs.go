package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"interview/backend/internal/httpx"
)

// handleMessage /api/message：转写落库 / 查询。
func (s *Server) handleMessage(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		body := httpx.ReadBodyJSON(r)
		sid, ok := bodyFloat(body, "session_id")
		message := bodyString(body, "message")
		if !ok || sid == 0 || message == "" {
			httpx.Err(w, 400, "session_id 与 message 必填")
			return
		}
		speaker := bodyString(body, "speaker")
		speakerType := bodyString(body, "speaker_type")
		if speakerType == "" {
			if speaker == "user" {
				speakerType = "user"
			} else {
				speakerType = "ai"
			}
		}
		if speaker == "" {
			if speakerType == "user" {
				speaker = "user"
			} else {
				speaker = bodyString(body, "speaker_id")
			}
		}
		speakerID := bodyString(body, "speaker_id")
		if speakerID == "" {
			if speakerType == "user" {
				speakerID = "user"
			} else {
				speakerID = speaker
			}
		}
		round := int64(1)
		if f, ok := bodyFloat(body, "round"); ok && f != 0 {
			round = int64(f)
		}
		var startMs, endMs, confidence *float64
		if f, ok := bodyFloat(body, "start_ms"); ok {
			startMs = &f
		}
		if f, ok := bodyFloat(body, "end_ms"); ok {
			endMs = &f
		}
		if f, ok := bodyFloat(body, "confidence"); ok {
			confidence = &f
		}
		var segmentID *string
		if v, ok := body["stepfun_segment_id"].(string); ok {
			segmentID = &v
		}
		row, err := s.Store.InsertMessage(r.Context(), int64(sid), speaker, speakerType, speakerID,
			bodyString(body, "speaker_name"), message, round, startMs, endMs, confidence, segmentID)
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
		rows, err := s.Store.ListMessages(r.Context(), n)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		httpx.JSON(w, 200, rows)
	default:
		methodNotAllowed(w)
	}
}

var validEventTypes = map[string]bool{"stage_change": true, "interrupt": true, "yield": true, "speak_grant": true}

// handleEvents /api/events：调度事件批量入库 / 查询。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		body := httpx.ReadBodyJSON(r)
		sid, ok := bodyFloat(body, "session_id")
		arr, isArr := body["events"].([]any)
		if !ok || sid == 0 || !isArr || len(arr) == 0 {
			httpx.Err(w, 400, "session_id 与 events[] 必填")
			return
		}
		var rows [][]any
		for _, item := range arr {
			e, _ := item.(map[string]any)
			if e == nil {
				continue
			}
			eventType, _ := e["event_type"].(string)
			if !validEventTypes[eventType] {
				continue
			}
			actor, _ := e["actor"].(string)
			target, _ := e["target"].(string)
			ts := numOf(e["timestamp_ms"])
			metadata := e["metadata"]
			if metadata == nil {
				metadata = map[string]any{}
			}
			mdJSON, _ := json.Marshal(metadata)
			rows = append(rows, []any{int64(sid), eventType, actor, target, int64(ts), string(mdJSON)})
		}
		if len(rows) == 0 {
			httpx.JSON(w, 200, map[string]any{"inserted": 0})
			return
		}
		n, err := s.Store.InsertEvents(r.Context(), int64(sid), rows)
		if err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, map[string]any{"inserted": n})
	case http.MethodGet:
		sid := r.URL.Query().Get("session_id")
		if sid == "" {
			httpx.Err(w, 400, "必须提供 session_id")
			return
		}
		n, _ := strconv.ParseInt(sid, 10, 64)
		rows, err := s.Store.ListEvents(r.Context(), n)
		if err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "服务端错误", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, rows)
	default:
		methodNotAllowed(w)
	}
}
