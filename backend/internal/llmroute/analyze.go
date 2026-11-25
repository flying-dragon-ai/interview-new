package llmroute

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"interview/backend/internal/engine"
	"interview/backend/internal/httpx"
	"interview/backend/internal/llm"
	"interview/backend/internal/prompts"
	"interview/backend/internal/store"
	"interview/backend/internal/types"
)

const defaultAnalyzeDurationMs = 25 * 60 * 1000

// ErrSessionNotFound 会话不存在（handler 映射 404）。
var ErrSessionNotFound = errors.New("SESSION_NOT_FOUND")

// AnalyzeInput 对齐 TS AnalyzeInput。
type AnalyzeInput struct {
	Format         string
	Topic          string
	Transcripts    []types.Message
	Events         []types.GameEvent
	SessionStartAt int64
	DurationMs     int64
	VisualRows     []types.VisualFeatureRow
}

// RunAnalysis 规则引擎 + LLM 语义分 → 面后报告（不落库）。
func (s *Service) RunAnalysis(ctx context.Context, in AnalyzeInput) types.InterviewReport {
	if in.Format == "" {
		in.Format = "lgd"
	}
	var uts []prompts.UserTranscript
	for _, m := range in.Transcripts {
		if m.SenderID == "user" && m.Type == "message" {
			ts := m.Timestamp - in.SessionStartAt
			if ts < 0 {
				ts = 0
			}
			uts = append(uts, prompts.UserTranscript{Content: m.Content, TimestampMs: ts})
		}
	}
	var semantic *engine.SemanticScores
	if len(uts) > 0 {
		full, err := s.LLM.Call(ctx, prompts.BuildAnalysisPrompt(in.Topic, uts), 0.3, "")
		if err != nil {
			slog.Error("analyzeSession LLM 失败，退回规则引擎", "error", err)
		} else {
			var parsed struct {
				Scores *engine.SemanticScores `json:"scores"`
			}
			if llm.SafeJSONParse(full, &parsed) && parsed.Scores != nil {
				semantic = parsed.Scores
			}
		}
	}
	var visualStats *types.VisualStats
	if len(in.VisualRows) > 0 {
		visualStats = engine.SummarizeVisual(in.VisualRows)
	}
	return engine.BuildReport(engine.BuildReportInput{
		Format:         in.Format,
		Transcripts:    in.Transcripts,
		Events:         in.Events,
		SessionStartAt: in.SessionStartAt,
		DurationMs:     in.DurationMs,
		Semantic:       semantic,
		VisualEnabled:  visualStats != nil,
		VisualStats:    visualStats,
	})
}

func (s *Service) handleAnalyze(w http.ResponseWriter, r *http.Request, payload map[string]any) {
	format := "lgd"
	if textField(payload, "format", "") == "panel" {
		format = "panel"
	}
	in := AnalyzeInput{
		Format:         format,
		Topic:          textField(payload, "topic", ""),
		SessionStartAt: time.Now().UnixMilli(),
		DurationMs:     defaultAnalyzeDurationMs,
	}
	if v, ok := finiteNumber(payload["sessionStartAt"]); ok {
		in.SessionStartAt = int64(v)
	}
	if v, ok := finiteNumber(payload["durationMs"]); ok {
		in.DurationMs = int64(v)
	}
	in.Transcripts = decodeSlice[types.Message](payload["messages"])
	in.Events = decodeSlice[types.GameEvent](payload["events"])
	in.VisualRows = decodeSlice[types.VisualFeatureRow](payload["visual_rows"])
	report := s.RunAnalysis(r.Context(), in)
	if v, ok := finiteNumber(payload["session_id"]); ok {
		id := int64(v)
		report.SessionID = &id
	}
	httpx.JSON(w, 200, report)
}

func decodeSlice[T any](v any) []T {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}
	raw, _ := json.Marshal(arr)
	var out []T
	_ = json.Unmarshal(raw, &out)
	return out
}

func parseTS(ts string) (int64, bool) {
	t, err := time.Parse("2006-01-02T15:04:05.000Z", ts)
	if err != nil {
		t, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return 0, false
		}
	}
	return t.UnixMilli(), true
}

func rowToMessage(r map[string]any, i int, sessionStartAt int64) types.Message {
	isUser := store.StringOf(r, "speaker") == "user" || store.StringOf(r, "speaker_type") == "user"
	senderID := store.StringOf(r, "speaker_id")
	if senderID == "" {
		senderID = store.StringOf(r, "speaker")
	}
	if isUser {
		senderID = "user"
	} else if senderID == "" {
		senderID = "ai"
	}
	senderName := store.StringOf(r, "speaker_name")
	if senderName == "" {
		if isUser {
			senderName = "陈明"
		} else {
			senderName = "AI"
		}
	}
	timestamp := sessionStartAt
	if ts, ok := parseTS(store.StringOf(r, "created_at")); ok {
		timestamp = ts
	}
	id := strconv.Itoa(i)
	if n, ok := r["id"].(int64); ok {
		id = strconv.FormatInt(n, 10)
	}
	m := types.Message{
		ID: id, SenderID: senderID, SenderName: senderName,
		Content: store.StringOf(r, "message"), Timestamp: timestamp, Type: "message",
	}
	if v, ok := r["start_ms"].(float64); ok {
		m.StartMs = &v
	}
	if v, ok := r["end_ms"].(float64); ok {
		m.EndMs = &v
	}
	if v, ok := r["confidence"].(float64); ok {
		m.Confidence = &v
	}
	if v := store.StringOf(r, "stepfun_segment_id"); v != "" {
		m.StepfunSegmentID = &v
	}
	return m
}

// AnalyzeSession 服务端分析路径：读 DB → 规则引擎 + LLM → 幂等落库。
func AnalyzeSession(ctx context.Context, st *store.Store, s *Service, sessionID int64) (types.InterviewReport, bool, error) {
	session, err := st.GetSession(ctx, sessionID)
	if err != nil {
		return types.InterviewReport{}, false, err
	}
	if session == nil {
		return types.InterviewReport{}, false, ErrSessionNotFound
	}
	topic := store.StringOf(session, "topic")
	transcriptRows, err := st.ListMessages(ctx, sessionID)
	if err != nil {
		return types.InterviewReport{}, false, err
	}
	eventRows, err := st.ListEvents(ctx, sessionID)
	if err != nil {
		eventRows = nil
	}
	visualRows, err := st.ListVisual(ctx, sessionID)
	if err != nil {
		visualRows = nil
	}
	now := time.Now().UnixMilli()
	sessionStartAt := now
	if ts, ok := parseTS(store.StringOf(session, "started_at")); ok {
		sessionStartAt = ts
	}
	endedAt := now
	if ts, ok := parseTS(store.StringOf(session, "ended_at")); ok {
		endedAt = ts
	}
	durationMs := endedAt - sessionStartAt
	if durationMs < 60000 {
		durationMs = 60000
	}
	transcripts := make([]types.Message, 0, len(transcriptRows))
	for i, r := range transcriptRows {
		transcripts = append(transcripts, rowToMessage(r, i, sessionStartAt))
	}
	events := make([]types.GameEvent, 0, len(eventRows))
	for _, r := range eventRows {
		ev := types.GameEvent{
			EventType: store.StringOf(r, "event_type"),
			Actor:     store.StringOf(r, "actor"),
			Target:    store.StringOf(r, "target"),
		}
		if n, ok := r["timestamp_ms"].(int64); ok {
			ev.TimestampMs = n
		}
		if md, ok := r["metadata"].(map[string]any); ok {
			ev.Metadata = md
		}
		events = append(events, ev)
	}
	var visuals []types.VisualFeatureRow
	for _, r := range visualRows {
		v := types.VisualFeatureRow{Emotion: store.StringOf(r, "emotion")}
		if f, ok := r["timestamp_ms"].(float64); ok {
			v.TimestampMs = f
		}
		if f, ok := r["eye_contact"].(float64); ok {
			v.EyeContact = f
		}
		if f, ok := r["engagement"].(float64); ok {
			v.Engagement = f
		}
		if hp, ok := r["head_pose"].(map[string]any); ok {
			raw, _ := json.Marshal(hp)
			_ = json.Unmarshal(raw, &v.HeadPose)
		}
		visuals = append(visuals, v)
	}
	format := store.StringOf(session, "format")
	if format == "" {
		format = "lgd"
	}
	report := s.RunAnalysis(ctx, AnalyzeInput{
		Format: format, Topic: topic, Transcripts: transcripts, Events: events,
		SessionStartAt: sessionStartAt, DurationMs: durationMs, VisualRows: visuals,
	})
	report.SessionID = &sessionID
	persisted := false
	if err := st.ReplaceReport(ctx, sessionID, report.OverallScore,
		store.JSONOf(report.Dimensions), store.JSONOf(engine.CollectEvidence(report)), store.JSONOf(report.Suggestions)); err != nil {
		slog.Error("reports 落库失败", "error", err)
	} else {
		persisted = true
	}
	return report, persisted, nil
}
