package engine

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"interview/backend/internal/types"
)

func testMessage(id, sender, content string, start, end float64) types.Message {
	name := sender
	if sender == "user" {
		name = "我"
	}
	return types.Message{
		ID: id, SenderID: sender, SenderName: name, Content: content, Type: "message",
		Timestamp: int64(start), StartMs: &start, EndMs: &end,
	}
}

func reportFixture() []types.Message {
	return []types.Message{
		testMessage("m1", "user", "首先我建议按成本、时效、风险三个维度拆解，其次给出结论", 0, 6000),
		testMessage("m2", "c1", "我同意你的框架，补充一点风险", 7000, 11000),
		testMessage("m3", "user", "我同意林清的风险判断，也支持成本优先，另外我提议我们统一按成本优先", 12000, 18000),
		testMessage("m4", "c2", "那我来总结一下", 19000, 21000),
	}
}

func reportInput(format string) BuildReportInput {
	return BuildReportInput{Format: format, Transcripts: reportFixture(), DurationMs: 600000}
}

var wantLGDWeights = map[string]float64{
	"content": 20, "teamwork": 20, "structure": 15, "leadership": 15,
	"stress": 10, "communication": 10, "voice": 8, "visual": 2,
}

var wantPanelWeights = map[string]float64{
	"jobFit": 25, "analysis": 15, "star": 15, "communication": 10, "growth": 10,
	"motivation": 10, "resilience": 10, "questions": 3, "voiceVisual": 2,
}

var wantLGDVoiceWeights = map[string]float64{
	"content": 21, "teamwork": 21, "structure": 15, "leadership": 15,
	"stress": 10, "communication": 10, "voice": 8, "visual": 0,
}

var wantPanelVoiceWeights = map[string]float64{
	"jobFit": 26, "analysis": 16, "star": 15, "communication": 10, "growth": 10,
	"motivation": 10, "resilience": 10, "questions": 3, "voiceVisual": 0,
}

func dimensionScores(report types.InterviewReport) map[string]float64 {
	out := make(map[string]float64, len(report.Dimensions))
	for key, dim := range report.Dimensions {
		out[key] = dim.Score
	}
	return out
}

func TestBuildReport(t *testing.T) {
	lgdRules := map[string]float64{
		"content": 58, "teamwork": 50, "structure": 40, "leadership": 25,
		"stress": 82, "communication": 55, "voice": 45,
	}
	panelRules := map[string]float64{
		"jobFit": 8, "analysis": 40, "star": 0, "communication": 55, "growth": 13,
		"motivation": 42, "resilience": 52, "questions": 0,
	}
	stats := &types.VisualStats{
		ValidRows: 60, EyeContactRatio: 0.8, NervousRatio: 0.1, HeadDownRatio: 0.1,
		HeadTurnRatio: 0.1, HeadPoseRatio: 0.2, EngagementRatio: 0.9, RawScore: 80,
		Evidence: []types.Evidence{{ID: "visual-stats-evidence"}},
	}
	for _, tt := range []struct {
		name, format, visualID string
		visualEnabled          bool
		stats                  *types.VisualStats
		rules, weights         map[string]float64
		visualScore, overall   float64
		visualNote             string
		visualMetrics          map[string]any
	}{
		{"lgd voice-only", "lgd", "visual", false, stats, lgdRules, wantLGDVoiceWeights, 0, 50,
			"本场未开启摄像头，视觉维度不参与评分，权重已按比例分摊至其余维度", nil},
		{"panel voice-only", "panel", "voiceVisual", false, stats, panelRules, wantPanelVoiceWeights, 45, 25,
			"本场未开启摄像头，仅评估语音表现，视觉权重已按比例分摊", map[string]any{"话语权占比": "67%", "语速字每分": float64(300)}},
		{"lgd visual enabled", "lgd", "visual", true, stats, lgdRules, wantLGDWeights, 85, 50, "",
			map[string]any{"眼神接触": "80%", "紧张占比": "10%"}},
		{"panel visual enabled", "panel", "voiceVisual", true, stats, panelRules, wantPanelWeights, 61, 25, "",
			map[string]any{"话语权占比": "67%", "眼神接触": "80%"}},
		{"lgd enabled without stats", "lgd", "visual", true, nil, lgdRules, wantLGDWeights, 0, 49, "",
			map[string]any{"眼神接触": "0%", "紧张占比": "0%"}},
		{"panel enabled without stats", "panel", "voiceVisual", true, nil, panelRules, wantPanelWeights, 27, 25, "",
			map[string]any{"话语权占比": "67%", "眼神接触": "0%"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := reportInput(tt.format)
			in.VisualEnabled, in.VisualStats = tt.visualEnabled, tt.stats
			// 这三项虽然属于 SemanticScores，TS 只对它们使用规则分。
			in.Semantic = &SemanticScores{Voice: new(100.0), Visual: new(100.0), VoiceVisual: new(100.0)}
			r := BuildReport(in)
			if r.Format != tt.format || r.SessionID != nil || r.OverallScore != tt.overall || r.Band != "重点改进" || r.BandAdvice != "需要系统性准备后再来一场" {
				t.Errorf("report header = format %q, sessionID %v, score %v, band %q, advice %q", r.Format, r.SessionID, r.OverallScore, r.Band, r.BandAdvice)
			}
			if !maps.Equal(r.Weights, tt.weights) || sumWeights(r.Weights) != 100 {
				t.Errorf("weights = %v, want %v, sum 100", r.Weights, tt.weights)
			}
			wantScores := maps.Clone(tt.rules)
			wantScores[tt.visualID] = tt.visualScore
			if got := dimensionScores(r); !maps.Equal(got, wantScores) {
				t.Errorf("dimensions = %v, want %v", got, wantScores)
			}
			for key, dim := range r.Dimensions {
				if dim.Max != 100 || dim.Evidence == nil {
					t.Errorf("%s: max = %v, evidence = %#v", key, dim.Max, dim.Evidence)
				}
			}
			status := "not_enabled"
			if tt.visualEnabled {
				status = "enabled"
			}
			if d := r.Dimensions[tt.visualID]; d.Status != status || d.Note != tt.visualNote || !reflect.DeepEqual(d.Metrics, tt.visualMetrics) || len(d.Evidence) != 0 {
				t.Errorf("%s = %+v, want status %q, note %q, metrics %v, no evidence", tt.visualID, d, status, tt.visualNote, tt.visualMetrics)
			}
		})
	}
}

func TestBuildReportSemanticBlend(t *testing.T) {
	const rule = "规则引擎实算"
	const lgdAI = "规则引擎实算 + AI 语义分析"
	const panelAI = "面试官逐题评分 + AI 语义分析"
	for _, tt := range []struct {
		name, format, dimension string
		semantic                *SemanticScores
		score, overall          float64
		note                    string
	}{
		{"absent", "lgd", "content", nil, 58, 50, rule},
		{"empty object", "lgd", "content", &SemanticScores{}, 58, 50, rule},
		{"boost", "lgd", "content", &SemanticScores{
			Content: new(100.0), Teamwork: new(100.0), Structure: new(100.0), Leadership: new(100.0),
			Stress: new(100.0), Communication: new(100.0),
		}, 79, 73, lgdAI},
		{"explicit zero", "lgd", "content", &SemanticScores{Content: new(0.0)}, 29, 44, lgdAI},
		{"clamp below zero", "lgd", "content", &SemanticScores{Content: new(-12.0)}, 29, 44, lgdAI},
		{"clamp over 100", "lgd", "content", &SemanticScores{Content: new(127.0)}, 79, 54, lgdAI},
		{"round before blending", "lgd", "content", &SemanticScores{Content: new(82.5)}, 71, 52, lgdAI},
		{"ignore nonfinite scores", "lgd", "content", &SemanticScores{Content: new(math.NaN())}, 58, 50, lgdAI},
		{"job fit and STAR", "panel", "jobFit", &SemanticScores{JobFit: new(0.0), Star: new(80.0)}, 4, 30, panelAI},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := reportInput(tt.format)
			in.Semantic = tt.semantic
			r := BuildReport(in)
			d := r.Dimensions[tt.dimension]
			if d.Score != tt.score || r.OverallScore != tt.overall || d.Note != tt.note || len(d.Metrics) == 0 || len(d.Evidence) == 0 && tt.format == "lgd" {
				t.Errorf("%s = %+v, overall = %v, want score %v, overall %v and note %q", tt.dimension, d, r.OverallScore, tt.score, tt.overall, tt.note)
			}
		})
	}
}

func TestBuildReportPanelSTAR(t *testing.T) {
	in := BuildReportInput{
		Format: "panel",
		Transcripts: []types.Message{
			testMessage("m1", "user", "当时负责这个项目，首先我做了调研，结果提升了20%。我希望长期发展，你怎么看？", 0, 6000),
			testMessage("m2", "user", "我同意。请问团队的目标是什么?", 12000, 18000),
		},
		Events: []types.GameEvent{{EventType: "interrupt", Target: "user", TimestampMs: 10000}},
	}
	r := BuildReport(in)
	wantScores := map[string]float64{
		"jobFit": 68, "analysis": 20, "star": 100, "communication": 32, "growth": 63,
		"motivation": 59, "resilience": 30, "questions": 67, "voiceVisual": 45,
	}
	if got := dimensionScores(r); !maps.Equal(got, wantScores) || r.OverallScore != 56 {
		t.Errorf("dimensions = %v, overall = %v, want %v and 56", got, r.OverallScore, wantScores)
	}
	for key, want := range map[string]map[string]any{
		"jobFit":        {"回答条数": 2, "STAR完整度": "4/4"},
		"star":          {"情境": "有", "任务": "有", "行动": "有", "结果": "有"},
		"communication": {"口头禅占比": "1.9%", "语速字每分": float64(270)},
		"motivation":    {"动机表达标记": 2},
		"resilience":    {"追问后回应次数": 1, "恢复时长ms": float64(2000)},
		"questions":     {"反问问题数": 2},
	} {
		if got := r.Dimensions[key].Metrics; !maps.Equal(got, want) {
			t.Errorf("%s metrics = %v, want %v", key, got, want)
		}
	}
	wantIDs := []string{"ev-jobFit-0", "ev-analysis-0", "ev-star-0", "ev-communication-0", "ev-growth-0", "ev-motivation-0", "ev-resilience-1", "ev-questions-0", "ev-questions-1"}
	var ids []string
	for _, e := range CollectEvidence(r) {
		ids = append(ids, e.ID)
	}
	if !slices.Equal(ids, wantIDs) {
		t.Errorf("evidence IDs = %v, want %v", ids, wantIDs)
	}
}

func TestBuildReportEmpty(t *testing.T) {
	r := BuildReport(BuildReportInput{Format: "panel", DurationMs: 600000})
	if len(r.Dimensions) != 9 || r.OverallScore != 12 {
		t.Errorf("empty panel report: dimensions = %d, overall = %v", len(r.Dimensions), r.OverallScore)
	}
	if got := CollectEvidence(r); got == nil || len(got) != 0 {
		t.Errorf("empty report evidence = %#v, want []", got)
	}
}

func TestBuildReportOptions(t *testing.T) {
	in := reportInput("lgd")
	base := BuildReport(in)
	bonus := buildReport(in, reportOptions{summaryByUser: true})
	if bonus.OverallScore != base.OverallScore+6 {
		t.Errorf("summary score = %v, want base %v + 6", bonus.OverallScore, base.OverallScore)
	}

	weights := map[string]float64{"content": 100}
	r := buildReport(in, reportOptions{summaryByUser: true, weights: weights, sessionID: new(int64(42))})
	if !maps.Equal(r.Weights, weights) || r.OverallScore != 64 || r.Band != "待提升" || r.SessionID == nil || *r.SessionID != 42 {
		t.Errorf("custom report: weights = %v, score = %v, band = %q, session ID = %v", r.Weights, r.OverallScore, r.Band, r.SessionID)
	}
	full := BuildReportInput{Format: "lgd"}
	for i := range 6 {
		full.Transcripts = append(full.Transcripts, testMessage(strconv.Itoa(i), "user", "首先建议先给框架", 0, 1000))
	}
	if r := buildReport(full, reportOptions{summaryByUser: true, weights: weights}); r.OverallScore != 100 || r.Band != "优秀" {
		t.Errorf("summary score at ceiling = %v/%s, want 100/优秀", r.OverallScore, r.Band)
	}
}

func TestReportSuggestions(t *testing.T) {
	for _, tt := range []struct {
		format string
		want   []string
	}{
		{"lgd", []string{
			"有效推动而非强势主导：用提问把沉默的人拉进来，用共识句收束分歧。",
			"主动搭框架：开场先给出讨论结构和时间分配，讨论中做阶段小结。",
			"提高话语权占比：发言次数偏少或单次过短，试着每次多说一层理由。",
			"多回应他人：先复述对方要点，再给出你的补充或不同意见，让讨论真正接上。",
		}},
		{"panel", []string{
			"用 STAR 讲经历：情境、任务、行动、结果四段齐全，结果要量化。",
			"反问要体现思考：问业务难点、团队现状或岗位的衡量标准，别问官网能查到的。",
			"回答要贴岗位：把经历里的动作和岗位的关键能力一一对应起来。",
			"成长类问题要给具体例子：学过什么、怎么学的、带来了什么变化。",
		}},
	} {
		t.Run(tt.format, func(t *testing.T) {
			if got := BuildReport(reportInput(tt.format)).Suggestions; !slices.Equal(got, tt.want) {
				t.Errorf("suggestions = %q, want %q", got, tt.want)
			}
		})
	}
	if got := buildSuggestions(nil, nil); !slices.Equal(got, []string{"本场数据不足，建议完整参与一次再来查看报告。"}) {
		t.Errorf("fallback suggestions = %q", got)
	}
}

func textEvidence(id string, index int, stamp int64, content, hint string) types.Evidence {
	return types.Evidence{ID: id, Modality: "text", TimestampMs: stamp, Content: content, DimensionHint: hint, MessageIndex: &index}
}

func TestCollectEvidence(t *testing.T) {
	in := reportInput("lgd")
	// startMs=0 必须优先于非零 timestamp。
	in.Transcripts[0].Timestamp = 123
	want := []types.Evidence{
		textEvidence("ev-content-0", 0, 0, in.Transcripts[0].Content, "content"),
		textEvidence("ev-content-2", 2, 12000, in.Transcripts[2].Content, "content"),
		textEvidence("ev-teamwork-2", 2, 12000, in.Transcripts[2].Content, "teamwork"),
		textEvidence("ev-structure-0", 0, 0, in.Transcripts[0].Content, "content"),
		textEvidence("ev-stress-2", 2, 12000, in.Transcripts[2].Content, "stress"),
		textEvidence("ev-communication-0", 0, 0, in.Transcripts[0].Content, "content"),
	}
	if got := CollectEvidence(BuildReport(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("evidence = %+v, want %+v", got, want)
	}
}

func TestTextEvidenceLimitAndUTF16Slice(t *testing.T) {
	for _, tt := range []struct{ name, content, prefix string }{
		{"BMP", "首先" + strings.Repeat("中", 100), "首先" + strings.Repeat("中", 78)},
		{"paired surrogate", "首先" + strings.Repeat("😀", 40), "首先" + strings.Repeat("😀", 39)},
		{"split surrogate", "首先中" + strings.Repeat("😀", 40), "首先中" + strings.Repeat("😀", 38) + "\ufffd"},
		{"marker outside the slice", strings.Repeat("中", 81) + "首先", strings.Repeat("中", 80)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := BuildReportInput{Format: "lgd", Transcripts: []types.Message{
				{SenderID: "user", Type: "system", Content: "首先不计"},
				{SenderID: "ai", Type: "message", Content: "首先不计"},
				{SenderID: "user", Type: "message", Content: tt.content, Timestamp: 3000},
				testMessage("m3", "user", "首先第二条", 500.75, 700),
				testMessage("m4", "user", "首先超出两条上限", 200, 300),
			}}
			want := []types.Evidence{
				textEvidence("ev-content-2", 2, 3000, tt.prefix, "content"),
				textEvidence("ev-content-3", 3, 500, "首先第二条", "content"),
			}
			if got := BuildReport(in).Dimensions["content"].Evidence; !reflect.DeepEqual(got, want) {
				t.Errorf("evidence = %+v, want %+v", got, want)
			}
		})
	}
}

func TestSemanticScoresJSON(t *testing.T) {
	for _, input := range []string{
		`{}`,
		`{"content":0,"teamwork":1,"structure":2,"leadership":3,"stress":4,"communication":5,"voice":6,"visual":7,"jobFit":8,"analysis":9,"star":10,"growth":11,"motivation":12,"resilience":13,"questions":14,"voiceVisual":15}`,
	} {
		var sem SemanticScores
		if err := json.Unmarshal([]byte(input), &sem); err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(sem)
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]float64
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(input), &want); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got, want) {
			t.Errorf("semantic scores JSON = %s, want %s", out, input)
		}
	}
}

func TestReportJSONContract(t *testing.T) {
	in := reportInput("lgd")
	r := BuildReport(in)
	const focus = "考察核心：候选人在多人互动中的协作、影响与贡献能力——评价官关注你如何与他人共同推进讨论，而非单打独斗的个人表现。"
	if r.CoreFocus != focus {
		t.Errorf("core focus = %q, want %q", r.CoreFocus, focus)
	}
	if _, err := time.Parse("2006-01-02T15:04:05.000Z", r.CreatedAt); err != nil {
		t.Errorf("created_at must be ISO UTC with three decimal places: %v", err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"band", "band_advice", "core_focus", "created_at", "dimensions", "format", "overall_score", "session_id", "suggestions", "weights"}
	if got := slices.Sorted(maps.Keys(obj)); !slices.Equal(got, wantKeys) || string(obj["session_id"]) != "null" {
		t.Errorf("report keys = %v, session_id = %s", got, obj["session_id"])
	}
	var dims map[string]map[string]json.RawMessage
	if err := json.Unmarshal(obj["dimensions"], &dims); err != nil {
		t.Fatal(err)
	}
	if d := dims["visual"]; !slices.Equal(slices.Sorted(maps.Keys(d)), []string{"evidence", "max", "note", "score", "status"}) || string(d["evidence"]) != "[]" {
		t.Errorf("disabled visual JSON = %s", obj["dimensions"])
	}
	var evidence []map[string]json.RawMessage
	if err := json.Unmarshal(dims["content"]["evidence"], &evidence); err != nil {
		t.Fatal(err)
	}
	wantEvidenceKeys := []string{"content", "dimension_hint", "id", "message_index", "modality", "timestamp_ms"}
	if len(evidence) != 2 || !slices.Equal(slices.Sorted(maps.Keys(evidence[0])), wantEvidenceKeys) || string(evidence[0]["message_index"]) != "0" {
		t.Errorf("text evidence JSON = %s", dims["content"]["evidence"])
	}
}

func TestBuildReport200Messages(t *testing.T) {
	var transcripts []types.Message
	for i := range 200 {
		sender, name, content := "ai"+strconv.Itoa(i%3), "AI"+strconv.Itoa(i%3), "我同意，补充一个落地视角。"
		if i%3 == 0 {
			sender, name, content = "user", "陈明", "首先我认为应该先做用户调研，其次分析竞品，我同意补充一点。"
		}
		m := testMessage(strconv.Itoa(i), sender, content, float64(i*5000), float64(i*5000+4000))
		m.SenderName, m.Timestamp = name, m.Timestamp+1_000_000
		transcripts = append(transcripts, m)
	}
	var events []types.GameEvent
	for i := range 20 {
		events = append(events, types.GameEvent{
			EventType: "interrupt", Actor: "ai" + strconv.Itoa(i%3), Target: "user", TimestampMs: int64(i * 30_000),
			Metadata: map[string]any{"rule": "user_over_30s"},
		})
	}
	start := time.Now()
	r := BuildReport(BuildReportInput{Format: "lgd", Transcripts: transcripts, Events: events, SessionStartAt: 1_000_000, DurationMs: 20 * 60 * 1000})
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Errorf("report took %v, want <1s", elapsed)
	}
	if r.OverallScore <= 0 || len(r.Dimensions["content"].Evidence) != 2 {
		t.Errorf("performance fixture score = %v, content evidence = %v", r.OverallScore, r.Dimensions["content"].Evidence)
	}
}
