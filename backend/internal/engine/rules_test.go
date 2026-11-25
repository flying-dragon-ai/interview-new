package engine

import (
	"maps"
	"math"
	"reflect"
	"testing"

	"interview/backend/internal/types"
)

func TestComputeRuleMetrics(t *testing.T) {
	for _, tt := range []struct {
		name           string
		transcripts    []types.Message
		events         []types.GameEvent
		sessionStartAt int64
		want           ruleMetrics
	}{
		{
			name:        "reportEngine fixture",
			transcripts: reportFixture(),
			want: ruleMetrics{
				userMessageCount: 2, totalMessageCount: 4, userSpeakMs: 12000, totalSpeakMs: 18000,
				voiceShareByTime: 67, voiceShareByCount: 50, speakingRateWpm: 300, responseCount: 2,
				pushDiscussionCount: 3, structureMarkerCount: 2, consensusCount: 1,
				timeDistribution: []timeBucket{{0, 60}},
			},
		},
		{
			name:           "UTF-16 and JS whitespace, overlaps, recovery in input order, five minute buckets",
			sessionStartAt: 1000,
			transcripts: []types.Message{
				{Type: "message", SenderID: "user", Content: "首先嗯嗯 你怎么看？\ufeff😀", Timestamp: 123, StartMs: new(301000.5), EndMs: new(302000.5)},
				{Type: "system", SenderID: "user", Content: "当时负责我推动结果", Timestamp: 1000},
				{Type: "message", SenderID: "user", Content: "\ufeff \u00a0\u2028", Timestamp: 1000},
				{Type: "message", SenderID: "c1", Content: "我理解", Timestamp: 5000},
				{Type: "message", SenderID: "user", Content: "我同意一方面另一方面？?\u0085", Timestamp: 2000},
				{Type: "message", SenderID: "user", Content: " \u0085 ", Timestamp: 5000, StartMs: new(0.0), EndMs: new(0.0)},
				{Type: "message", SenderID: "user", Content: "当时我负责推动，最终达成一致，大家怎么说？", Timestamp: 601000, EndMs: new(602000.0)},
			},
			events: []types.GameEvent{
				{EventType: "interrupt", Target: "user", TimestampMs: 1000},
				{EventType: "interrupt", Target: "user", TimestampMs: 301000},
				{EventType: "interrupt", Target: "user", TimestampMs: 700000},
				{EventType: "stage_change", Target: "user", TimestampMs: 2000},
				{EventType: "interrupt", Target: "c1", TimestampMs: 3000},
			},
			want: ruleMetrics{
				userMessageCount: 4, totalMessageCount: 5, userSpeakMs: 7920, totalSpeakMs: 8720,
				voiceShareByTime: 91, voiceShareByCount: 80, fillerCount: 3, fillerRatio: 6.5, speakingRateWpm: 348,
				interruptedCount: 3, interruptRecoveryMs: new(150001.0), responseCount: 1, pushDiscussionCount: 1,
				structureMarkerCount: 6, questionCount: 4, inviteCount: 2, consensusCount: 1,
				star: starFlags{true, true, true, true}, starCount: 4,
				timeDistribution: []timeBucket{{0, 16}, {300000, 13}, {600000, 21}},
			},
		},
		{
			name: "interrupt without any recovery",
			events: []types.GameEvent{
				{EventType: "interrupt", Target: "user", TimestampMs: 1000},
			},
			want: ruleMetrics{interruptedCount: 1, timeDistribution: []timeBucket{}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := computeRuleMetrics(tt.transcripts, tt.events, tt.sessionStartAt)
			if !reflect.DeepEqual(m, tt.want) {
				t.Errorf("metrics = %+v, want %+v", m, tt.want)
			}
			if tt.want.interruptedCount == 3 {
				r := BuildReport(BuildReportInput{Format: "lgd", Transcripts: tt.transcripts, Events: tt.events, SessionStartAt: tt.sessionStartAt})
				if d := r.Dimensions["stress"]; d.Score != 40 || d.Metrics["恢复时长ms"] != float64(150001) {
					t.Errorf("stress: %+v, want score 40, recovery 150001ms", d)
				}
				if d := r.Dimensions["communication"]; d.Metrics["口头禅占比"] != "6.5%" {
					t.Errorf("filler ratio metric = %v, want 6.5%%", d.Metrics["口头禅占比"])
				}
			}
		})
	}
}

func TestThresholdScore(t *testing.T) {
	for _, tt := range []struct {
		name                     string
		value, full, empty, want float64
	}{
		{"full", 5, 5, 0, 100},
		{"empty", 0, 5, 0, 0},
		{"midpoint", 2.5, 5, 0, 50},
		{"half rounds up", 2.525, 5, 0, 51},
		{"nonfinite", math.Inf(1), 5, 0, 0},
		{"full is checked first", 2, 0, 3, 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := thresholdScore(tt.value, tt.full, tt.empty); got != tt.want {
				t.Errorf("thresholdScore(%v, %v, %v) = %v, want %v", tt.value, tt.full, tt.empty, got, tt.want)
			}
		})
	}
}

func TestRuleAndSemanticScoreTogether(t *testing.T) {
	m1 := testMessage("m1", "user", "首先我建议按成本、时效、风险三个维度拆解，其次给出结论", 0, 6000)
	m1.Timestamp = 1000
	m2 := testMessage("m2", "c1", "我同意你的框架，补充一点风险", 7000, 11000)
	m2.Timestamp, m2.SenderName = 8000, "林清"
	r := BuildReport(BuildReportInput{
		Format: "lgd", Transcripts: []types.Message{m1, m2}, DurationMs: 600000,
		Semantic: &SemanticScores{Content: new(82.0), Structure: new(78.0), Teamwork: new(80.0), Leadership: new(70.0), Stress: new(75.0), Communication: new(80.0)},
	})
	d := r.Dimensions["content"]
	want := map[string]any{"观点数": 1, "推动讨论次数": 2, "结构标记数": 2}
	if !maps.Equal(d.Metrics, want) || d.Note != "规则引擎实算 + AI 语义分析" || d.Score != 61 || r.OverallScore != 53 {
		t.Errorf("content = %+v, overall = %v; want metrics %v, content 61, overall 53", d, r.OverallScore, want)
	}
}
