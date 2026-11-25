package engine

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"

	"interview/backend/internal/types"
)

func visualRows(n int, update func(int, *types.VisualFeatureRow)) []types.VisualFeatureRow {
	rows := make([]types.VisualFeatureRow, n)
	for i := range rows {
		rows[i] = types.VisualFeatureRow{TimestampMs: float64(i * 1000), EyeContact: 0.8, Emotion: "neutral", Engagement: 1}
		if update != nil {
			update(i, &rows[i])
		}
	}
	return rows
}

func TestSummarizeVisualScore(t *testing.T) {
	for _, tt := range []struct {
		name string
		rows []types.VisualFeatureRow
		want types.VisualStats
	}{
		{"perfect", visualRows(40, nil), types.VisualStats{ValidRows: 40, EyeContactRatio: 0.8, EngagementRatio: 1, RawScore: 100}},
		{"worst", visualRows(40, func(_ int, row *types.VisualFeatureRow) {
			row.EyeContact, row.Emotion, row.HeadPose, row.Engagement = 0, "nervous", types.VisualHeadPose{Pitch: -30, Yaw: 40}, 0
		}), types.VisualStats{ValidRows: 40, NervousRatio: 1, HeadDownRatio: 1, HeadTurnRatio: 1, HeadPoseRatio: 1, RawScore: 0}},
		{"linear midpoint", visualRows(40, func(_ int, row *types.VisualFeatureRow) { row.EyeContact = 0.5 }),
			types.VisualStats{ValidRows: 40, EyeContactRatio: 0.5, EngagementRatio: 1, RawScore: 88}},
		{"full score boundaries", visualRows(35, func(_ int, row *types.VisualFeatureRow) { row.EyeContact, row.Engagement = 0.7, 0.95 }),
			types.VisualStats{ValidRows: 35, EyeContactRatio: 0.7, EngagementRatio: 0.95, RawScore: 100}},
		{"round ratios to four decimal places and discard negative timestamps", []types.VisualFeatureRow{
			{TimestampMs: -1, EyeContact: 1, Emotion: "nervous", Engagement: 1},
			{TimestampMs: 0, EyeContact: 1, Emotion: "nervous", HeadPose: types.VisualHeadPose{Pitch: -16}, Engagement: 1},
			{TimestampMs: 1000, Engagement: 1},
			{TimestampMs: 2000},
		}, types.VisualStats{ValidRows: 3, EyeContactRatio: 0.3333, NervousRatio: 0.3333, HeadDownRatio: 0.3333, HeadPoseRatio: 0.3333, EngagementRatio: 0.6667, RawScore: 23}},
		{"empty", nil, types.VisualStats{RawScore: 50}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stats := SummarizeVisual(tt.rows)
			if stats == nil || stats.Evidence == nil {
				t.Fatalf("SummarizeVisual returned %#v, want non-nil stats and evidence", stats)
			}
			got := *stats
			got.Evidence = nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("stats = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSummarizeVisualHeadPoseUnion(t *testing.T) {
	for _, tt := range []struct {
		name              string
		turnFrom, turnEnd int
		turnRatio         float64
	}{
		{"non-overlapping", 4, 6, 0.2},
		{"overlapping", 2, 6, 0.4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stats := SummarizeVisual(visualRows(10, func(i int, row *types.VisualFeatureRow) {
				// 恰好 -15 度与 ±20 度都不算偏离。
				row.HeadPose.Pitch, row.HeadPose.Yaw = -15, float64(1-2*(i%2))*20
				if i < 4 {
					row.HeadPose.Pitch = -20
				}
				if i >= tt.turnFrom && i < tt.turnEnd {
					row.HeadPose.Yaw = -30
				}
			}))
			if stats.HeadDownRatio != 0.4 || stats.HeadTurnRatio != tt.turnRatio || stats.HeadPoseRatio != 0.6 {
				t.Errorf("pose ratios down/turn/union = %v/%v/%v, want 0.4/%v/0.6", stats.HeadDownRatio, stats.HeadTurnRatio, stats.HeadPoseRatio, tt.turnRatio)
			}
		})
	}
}

func TestNormalizeVisualRow(t *testing.T) {
	for _, tt := range []struct {
		name      string
		row, want types.VisualFeatureRow
	}{
		{"typed DB row", types.VisualFeatureRow{TimestampMs: 12000, Emotion: "angry", HeadPose: types.VisualHeadPose{Pitch: -8}, Engagement: 2},
			types.VisualFeatureRow{TimestampMs: 12000, Emotion: "neutral", HeadPose: types.VisualHeadPose{Pitch: -8}, Engagement: 1}},
		{"empty", types.VisualFeatureRow{}, types.VisualFeatureRow{Emotion: "neutral"}},
		{"nonfinite", types.VisualFeatureRow{TimestampMs: math.NaN(), EyeContact: math.Inf(1), Emotion: "happy", HeadPose: types.VisualHeadPose{Pitch: math.Inf(-1), Yaw: math.NaN(), Roll: math.Inf(1)}, Engagement: math.NaN()},
			types.VisualFeatureRow{Emotion: "happy"}},
		{"clamp ratios only", types.VisualFeatureRow{TimestampMs: -1, EyeContact: 2, Emotion: "serious", HeadPose: types.VisualHeadPose{Yaw: -30, Roll: 5}, Engagement: -2},
			types.VisualFeatureRow{TimestampMs: -1, EyeContact: 1, Emotion: "serious", HeadPose: types.VisualHeadPose{Yaw: -30, Roll: 5}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeVisualRow(tt.row); got != tt.want {
				t.Errorf("row = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVisualEnabledUsesCallerDecision(t *testing.T) {
	for _, tt := range []struct {
		name    string
		rows    int
		enabled bool
		want    string
		weight  float64
	}{
		{"short stats still returned", 10, false, "not_enabled", 0},
		{"caller excludes 29 rows", 29, false, "not_enabled", 0},
		{"caller includes 30 rows", 30, true, "enabled", 2},
		{"short but enabled by caller", 29, true, "enabled", 2},
		{"long but disabled by caller", 35, false, "not_enabled", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stats := SummarizeVisual(visualRows(tt.rows, func(_ int, r *types.VisualFeatureRow) { r.EyeContact, r.Engagement = 0.7, 0.95 }))
			if stats.ValidRows != tt.rows || stats.EyeContactRatio != 0.7 || stats.HeadPoseRatio != 0 || stats.EngagementRatio != 0.95 {
				t.Errorf("visual counters = %+v", stats)
			}
			in := reportInput("lgd")
			in.VisualStats, in.VisualEnabled = stats, tt.enabled
			r := BuildReport(in)
			if d := r.Dimensions["visual"]; d.Status != tt.want || r.Weights["visual"] != tt.weight || (tt.enabled && d.Metrics["眼神接触"] != "70%") {
				t.Errorf("visual = %+v, weight %v, want status %q, weight %v", d, r.Weights["visual"], tt.want, tt.weight)
			}
		})
	}
}

func visualEvidence(id string, ms int64, text string) types.Evidence {
	return types.Evidence{ID: id, TimestampMs: ms, Content: text, Modality: "visual", DimensionHint: "visual"}
}

func TestVisualDeviationEvidence(t *testing.T) {
	for _, tt := range []struct {
		name string
		rows []types.VisualFeatureRow
		want []types.Evidence
	}{
		{"gaze and nervous", visualRows(30, func(i int, row *types.VisualFeatureRow) {
			if i < 6 {
				row.EyeContact = 0.1
			} else if i >= 20 && i < 25 {
				row.Emotion = "nervous"
			}
		}), []types.Evidence{
			visualEvidence("ev_visual_001", 0, "00:00 起持续 6 秒视线偏离镜头"),
			visualEvidence("ev_visual_002", 20000, "00:20 起持续 5 秒表情紧张"),
		}},
		{"four deviation rows", visualRows(30, func(i int, row *types.VisualFeatureRow) {
			if i < 4 {
				row.EyeContact = 0.1
			}
		}), []types.Evidence{}},
		{"five rows but less than 4000ms", visualRows(5, func(i int, row *types.VisualFeatureRow) {
			row.EyeContact, row.TimestampMs = 0, float64(i)*999.9
		}), []types.Evidence{}},
		{"normal gaze at boundary", visualRows(40, func(_ int, row *types.VisualFeatureRow) { row.EyeContact = 0.5 }), []types.Evidence{}},
		{"irregular unsorted timestamps use wall clock, not row count", []types.VisualFeatureRow{
			{TimestampMs: 70000}, {TimestampMs: 61000.9}, {TimestampMs: 62000}, {TimestampMs: 62001}, {TimestampMs: 61999},
		}, []types.Evidence{visualEvidence("ev_visual_001", 61000, "01:01 起持续 10 秒视线偏离镜头")}},
		{"span half-second rounds up", visualRows(5, func(i int, row *types.VisualFeatureRow) {
			row.EyeContact = 0
			if i == 4 {
				row.TimestampMs = 4500
			}
		}), []types.Evidence{visualEvidence("ev_visual_001", 0, "00:00 起持续 6 秒视线偏离镜头")}},
		{"three chronological segments", visualRows(60, func(i int, row *types.VisualFeatureRow) {
			switch {
			case i < 20:
				row.EyeContact = 0.1
			case i < 40:
				row.Emotion = "nervous"
			default:
				row.HeadPose.Pitch = -40
			}
		}), []types.Evidence{
			visualEvidence("ev_visual_001", 0, "00:00 起持续 20 秒视线偏离镜头"),
			visualEvidence("ev_visual_002", 20000, "00:20 起持续 20 秒表情紧张"),
			visualEvidence("ev_visual_003", 40000, "00:40 起持续 20 秒低头"),
		}},
		{"four overlapping kinds, severity then stable ties", visualRows(5, func(_ int, row *types.VisualFeatureRow) {
			row.EyeContact, row.HeadPose, row.Emotion = 0, types.VisualHeadPose{Pitch: -30, Yaw: -21}, "nervous"
		}), []types.Evidence{
			visualEvidence("ev_visual_001", 0, "00:00 起持续 5 秒表情紧张"),
			visualEvidence("ev_visual_002", 0, "00:00 起持续 5 秒视线偏离镜头"),
			visualEvidence("ev_visual_003", 0, "00:00 起持续 5 秒低头"),
		}},
		{"head turn evidence", visualRows(5, func(_ int, row *types.VisualFeatureRow) { row.HeadPose.Yaw = -21 }),
			[]types.Evidence{visualEvidence("ev_visual_001", 0, "00:00 起持续 5 秒头部明显偏转")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := slices.Clone(tt.rows)
			if got := SummarizeVisual(tt.rows).Evidence; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("evidence = %+v, want %+v", got, tt.want)
			}
			if !slices.Equal(tt.rows, before) {
				t.Error("SummarizeVisual changed input rows")
			}
		})
	}
}

func TestVisualStatsJSONContract(t *testing.T) {
	stats := SummarizeVisual(visualRows(5, func(_ int, r *types.VisualFeatureRow) { r.EyeContact = 0 }))
	data, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatal(err)
	}
	want := []string{"engagementRatio", "evidence", "eyeContactRatio", "headDownRatio", "headPoseRatio", "headTurnRatio", "nervousRatio", "rawScore", "validRows"}
	if got := slices.Sorted(maps.Keys(obj)); !slices.Equal(got, want) {
		t.Errorf("visual stats keys = %v, want %v", got, want)
	}
	var evidence []map[string]json.RawMessage
	if err := json.Unmarshal(obj["evidence"], &evidence); err != nil {
		t.Fatal(err)
	}
	if len(evidence) != 1 || !slices.Equal(slices.Sorted(maps.Keys(evidence[0])), []string{"content", "dimension_hint", "id", "modality", "timestamp_ms"}) {
		t.Errorf("visual evidence JSON = %s", obj["evidence"])
	}
}
