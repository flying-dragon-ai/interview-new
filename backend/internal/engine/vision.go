package engine

import (
	"fmt"
	"math"
	"sort"

	"interview/backend/internal/types"
)

const (
	headDownPitch       = -15
	headTurnYaw         = 20
	deviationEyeContact = 0.5
	deviationMinSeconds = 5
	visualEvidenceMax   = 3
)

func finiteOrZero(value float64) float64 {
	if !isFinite(value) {
		return 0
	}
	return value
}

func normalizeVisualRow(row types.VisualFeatureRow) types.VisualFeatureRow {
	row.TimestampMs = finiteOrZero(row.TimestampMs)
	row.EyeContact = math.Max(0, math.Min(1, finiteOrZero(row.EyeContact)))
	row.Engagement = math.Max(0, math.Min(1, finiteOrZero(row.Engagement)))
	row.HeadPose.Pitch = finiteOrZero(row.HeadPose.Pitch)
	row.HeadPose.Yaw = finiteOrZero(row.HeadPose.Yaw)
	row.HeadPose.Roll = finiteOrZero(row.HeadPose.Roll)
	switch row.Emotion {
	case "happy", "nervous", "serious", "neutral":
	default:
		row.Emotion = "neutral"
	}
	return row
}

func headDown(row types.VisualFeatureRow) bool { return row.HeadPose.Pitch < headDownPitch }
func headTurn(row types.VisualFeatureRow) bool { return math.Abs(row.HeadPose.Yaw) > headTurnYaw }
func nervous(row types.VisualFeatureRow) bool  { return row.Emotion == "nervous" }

func roundVisualMean(sum float64, n int) float64 {
	if n == 0 {
		return 0
	}
	return jsRound((sum/float64(n))*10000) / 10000
}

// SummarizeVisual 汇总每秒采样的视觉特征。空输入也返回一份统计，
// 是否参与报告评分由调用方传入 VisualEnabled 决定。
func SummarizeVisual(rows []types.VisualFeatureRow) *types.VisualStats {
	normalized := make([]types.VisualFeatureRow, 0, len(rows))
	var eyes, engagement float64
	var nervousRows, downRows, turnRows, poseRows int
	for _, row := range rows {
		r := normalizeVisualRow(row)
		if r.TimestampMs < 0 {
			continue
		}
		normalized = append(normalized, r)
		eyes += r.EyeContact
		engagement += r.Engagement
		if nervous(r) {
			nervousRows++
		}
		down, turn := headDown(r), headTurn(r)
		if down {
			downRows++
		}
		if turn {
			turnRows++
		}
		if down || turn {
			poseRows++
		}
	}
	n := len(normalized)
	stats := &types.VisualStats{
		ValidRows:       n,
		EyeContactRatio: roundVisualMean(eyes, n),
		NervousRatio:    roundVisualMean(float64(nervousRows), n),
		HeadDownRatio:   roundVisualMean(float64(downRows), n),
		HeadTurnRatio:   roundVisualMean(float64(turnRows), n),
		HeadPoseRatio:   roundVisualMean(float64(poseRows), n),
		EngagementRatio: roundVisualMean(engagement, n),
	}
	stats.RawScore = scoreVisual(stats)
	stats.Evidence = extractVisualEvidence(normalized)
	return stats
}

// 维度内原始分（PRD C.2）；与 reportEngine 的 visualScore 是不同的口径。
func scoreVisual(stats *types.VisualStats) float64 {
	eyeScore := linearScore(stats.EyeContactRatio, 0.7, 0)
	emotionScore := linearScore(0.2-stats.NervousRatio, 0.2, 0)
	headScore := linearScore(0.3-stats.HeadPoseRatio, 0.3, 0)
	engagementScore := linearScore(stats.EngagementRatio, 0.95, 0.5)
	return jsRound(float64(eyeScore*0.4) + float64(emotionScore*0.3) + float64(headScore*0.2) + float64(engagementScore*0.1))
}

var visualDeviations = [...]struct {
	severity float64
	text     string
	matches  func(types.VisualFeatureRow) bool
}{
	{1, "视线偏离镜头", func(row types.VisualFeatureRow) bool { return row.EyeContact < deviationEyeContact }},
	{1, "低头", headDown},
	{0.9, "头部明显偏转", headTurn},
	{1.1, "表情紧张", nervous},
}

func formatTimestamp(ms float64) string {
	pad := func(n float64) string {
		s := jsNumberString(n)
		if len(s) < 2 {
			return "0" + s
		}
		return s
	}
	total := math.Max(0, math.Floor(ms/1000))
	return pad(math.Floor(total/60)) + ":" + pad(math.Mod(total, 60))
}

// extractVisualEvidence 对已归一化且非负时间戳的工作切片原地排序。
func extractVisualEvidence(rows []types.VisualFeatureRow) []types.Evidence {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].TimestampMs < rows[j].TimestampMs })
	type candidate struct {
		startMs  float64
		seconds  float64
		text     string
		severity float64
	}
	var candidates []candidate
	for _, deviation := range visualDeviations {
		var start, end float64
		count := 0
		flushRun := func() {
			spanMs := end - start
			if count >= deviationMinSeconds && spanMs >= (deviationMinSeconds-1)*1000 {
				seconds := jsRound(spanMs/1000) + 1
				candidates = append(candidates, candidate{start, seconds, deviation.text, seconds * deviation.severity})
			}
			count = 0
		}
		for _, row := range rows {
			if !deviation.matches(row) {
				flushRun()
				continue
			}
			if count == 0 {
				start = row.TimestampMs
			}
			end = row.TimestampMs
			count++
		}
		flushRun()
	}

	// 先按严重度截取前 3 段，再按时间呈现；两次排序都保留并列顺序。
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].severity > candidates[j].severity })
	if len(candidates) > visualEvidenceMax {
		candidates = candidates[:visualEvidenceMax]
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].startMs < candidates[j].startMs })
	evidence := make([]types.Evidence, 0, len(candidates))
	for i, c := range candidates {
		evidence = append(evidence, types.Evidence{
			ID:            fmt.Sprintf("ev_visual_%03d", i+1),
			Modality:      "visual",
			TimestampMs:   evidenceTimestamp(c.startMs),
			Content:       fmt.Sprintf("%s 起持续 %s 秒%s", formatTimestamp(c.startMs), jsNumberString(c.seconds), c.text),
			DimensionHint: "visual",
		})
	}
	return evidence
}
