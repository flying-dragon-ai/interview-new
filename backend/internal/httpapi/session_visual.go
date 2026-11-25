package httpapi

import (
	"encoding/json"
	"math"
	"net/http"

	"interview/backend/internal/httpx"
	"interview/backend/internal/types"
)

func marshalReportWithPersisted(report types.InterviewReport, persisted bool) ([]byte, error) {
	raw, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	// 在报告对象上追加 persisted 字段（对齐 TS {...report, persisted}）。
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	m["persisted"] = persisted
	return json.Marshal(m)
}

var visualEmotions = map[string]bool{"neutral": true, "happy": true, "nervous": true, "serious": true}

const visualMaxRows = 60

func clamp01(v any) float64 {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return math.Max(0, math.Min(1, f))
}

func numOf(v any) float64 {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// handleSessionVisual visual_features 读写（隐私 C3/C4：只含数值与情绪枚举）。
func (s *Server) handleSessionVisual(w http.ResponseWriter, r *http.Request, id int64) {
	switch r.Method {
	case http.MethodPost:
		body := httpx.ReadBodyJSON(r)
		arr, ok := body["rows"].([]any)
		if !ok || len(arr) == 0 {
			httpx.Err(w, 400, "rows[] 必填")
			return
		}
		if len(arr) > visualMaxRows {
			arr = arr[:visualMaxRows]
		}
		rows := make([][]any, 0, len(arr))
		for _, item := range arr {
			row, _ := item.(map[string]any)
			if row == nil {
				row = map[string]any{}
			}
			emotion, _ := row["emotion"].(string)
			if !visualEmotions[emotion] {
				emotion = "neutral"
			}
			pose, _ := row["head_pose"].(map[string]any)
			if pose == nil {
				pose = map[string]any{}
			}
			poseJSON, _ := json.Marshal(map[string]float64{
				"pitch": numOf(pose["pitch"]), "yaw": numOf(pose["yaw"]), "roll": numOf(pose["roll"]),
			})
			rows = append(rows, []any{
				id, numOf(row["timestamp_ms"]), clamp01(row["eye_contact"]),
				emotion, string(poseJSON), clamp01(row["engagement"]),
			})
		}
		n, err := s.Store.InsertVisual(r.Context(), rows)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		httpx.JSON(w, 200, map[string]any{"inserted": n})
	case http.MethodGet:
		rows, err := s.Store.ListVisual(r.Context(), id)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		httpx.JSON(w, 200, rows)
	default:
		methodNotAllowed(w)
	}
}
