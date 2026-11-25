// Package engine 生成面后报告，并汇总每秒采样的视觉特征。
package engine

import (
	"math"
	"sort"
	"strconv"
	"time"

	"interview/backend/internal/types"
)

// SemanticScores 对应 TS 的 Partial<Record<DimensionId, number>>。
// nil 表示未提供，和显式传入 0 分不同。
type SemanticScores struct {
	Content       *float64 `json:"content,omitempty"`
	Teamwork      *float64 `json:"teamwork,omitempty"`
	Structure     *float64 `json:"structure,omitempty"`
	Leadership    *float64 `json:"leadership,omitempty"`
	Stress        *float64 `json:"stress,omitempty"`
	Communication *float64 `json:"communication,omitempty"`
	Voice         *float64 `json:"voice,omitempty"`
	Visual        *float64 `json:"visual,omitempty"`
	JobFit        *float64 `json:"jobFit,omitempty"`
	Analysis      *float64 `json:"analysis,omitempty"`
	Star          *float64 `json:"star,omitempty"`
	Growth        *float64 `json:"growth,omitempty"`
	Motivation    *float64 `json:"motivation,omitempty"`
	Resilience    *float64 `json:"resilience,omitempty"`
	Questions     *float64 `json:"questions,omitempty"`
	VoiceVisual   *float64 `json:"voiceVisual,omitempty"`
}

// BuildReportInput 是报告规则引擎的输入。VisualEnabled 由调用方决定，
// 引擎不根据 VisualStats.ValidRows 重新判定。
type BuildReportInput struct {
	Format         string
	Transcripts    []types.Message
	Events         []types.GameEvent
	SessionStartAt int64
	DurationMs     int64
	Semantic       *SemanticScores
	VisualEnabled  bool
	VisualStats    *types.VisualStats
}

// reportOptions 保留 TS ReportInput 的可选规则，不扩大公开输入契约。
type reportOptions struct {
	jobFamily, level string
	weights          map[string]float64
	summaryByUser    bool
	sessionID        *int64
}

const summaryBonus = 6

var coreFocus = map[string]string{
	"lgd":   "考察核心：候选人在多人互动中的协作、影响与贡献能力——评价官关注你如何与他人共同推进讨论，而非单打独斗的个人表现。",
	"panel": "考察核心：候选人的个人素质与目标岗位的匹配度——评价官关注你在结构化问答（含 STAR 行为面试与追问）中展现的知识、经验与潜力。",
}

// BuildReport 根据转写、事件和可选语义分、视觉统计生成报告。
func BuildReport(in BuildReportInput) types.InterviewReport {
	return buildReport(in, reportOptions{})
}

func buildReport(in BuildReportInput, opts reportOptions) types.InterviewReport {
	m := computeRuleMetrics(in.Transcripts, in.Events, in.SessionStartAt)
	sem := in.Semantic
	if sem == nil {
		sem = &SemanticScores{}
	}
	var dimensions map[string]types.DimensionResult
	if in.Format == "panel" {
		dimensions = panelDimensions(in, m, sem)
	} else {
		dimensions = lgdDimensions(in, m, sem)
	}
	weights := opts.weights
	if weights == nil {
		weights = weightsFor(in.Format, weightOptions{
			jobFamily: opts.jobFamily,
			level:     opts.level,
			excluded:  excludedDimensions(in.Format, in.VisualEnabled),
		})
	}
	scores := make(map[string]float64, len(dimensions))
	for key, dim := range dimensions {
		scores[key] = dim.Score
	}
	order := dimensionOrder(in.Format)
	overall := computeOverall(scores, weights, orderedKeys(weights, order))
	if opts.summaryByUser {
		overall = clampScore(overall + summaryBonus)
	}
	band := scoreBand(overall)
	return types.InterviewReport{
		SessionID:    opts.sessionID,
		Format:       in.Format,
		OverallScore: overall,
		Band:         band.label,
		BandAdvice:   band.advice,
		CoreFocus:    coreFocus[in.Format],
		Dimensions:   dimensions,
		Weights:      weights,
		Suggestions:  buildSuggestions(dimensions, order),
		CreatedAt:    time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}

// CollectEvidence 按报告维度顺序合并各维度证据。
func CollectEvidence(report types.InterviewReport) []types.Evidence {
	out := []types.Evidence{}
	for _, key := range orderedKeys(report.Dimensions, dimensionOrder(report.Format)) {
		out = append(out, report.Dimensions[key].Evidence...)
	}
	return out
}

func blend(rule float64, semantic *float64) float64 {
	if semantic != nil && isFinite(*semantic) {
		return clampScore(rule*0.5 + clampScore(*semantic)*0.5)
	}
	return clampScore(rule)
}

func evidenceFrom(transcripts []types.Message, dimension string, markers []string) []types.Evidence {
	const limit = 2
	out := make([]types.Evidence, 0, limit)
	for index, msg := range transcripts {
		if msg.SenderID != "user" || msg.Type != "message" || !hasMarker(msg.Content, markers) {
			continue
		}
		timestamp := msg.Timestamp
		if msg.StartMs != nil {
			timestamp = evidenceTimestamp(*msg.StartMs)
		}
		out = append(out, types.Evidence{
			ID:            "ev-" + dimension + "-" + strconv.Itoa(index),
			Modality:      "text",
			TimestampMs:   timestamp,
			Content:       prefixUTF16(msg.Content, 80),
			DimensionHint: dimensionHint(dimension),
			MessageIndex:  &index,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func dimensionHint(dimension string) string {
	switch dimension {
	case "visual", "voiceVisual":
		return "visual"
	case "voice":
		return "voice"
	case "stress", "resilience":
		return "stress"
	case "teamwork", "leadership":
		return "teamwork"
	default:
		return "content"
	}
}

func visualScore(stats *types.VisualStats) float64 {
	if stats == nil {
		return 0
	}
	eye := clampScore(stats.EyeContactRatio * 100)
	steady := clampScore(stats.EngagementRatio * 100)
	calm := clampScore((1 - stats.NervousRatio) * 100)
	head := clampScore((1 - stats.HeadPoseRatio) * 100)
	return clampScore(float64(eye*0.35) + float64(steady*0.25) + float64(calm*0.2) + float64(head*0.2))
}

func visualRatios(stats *types.VisualStats) (eye, nervous string) {
	if stats == nil {
		return "0%", "0%"
	}
	return percent(jsRound(stats.EyeContactRatio * 100)), percent(jsRound(stats.NervousRatio * 100))
}

func speakingRateScore(rate float64) float64 {
	if rate > 0 {
		return thresholdScore(140-math.Abs(140-rate), 140, 60)
	}
	return 55
}

func voiceRuleScore(m ruleMetrics) float64 {
	share := thresholdScore(m.voiceShareByTime, 35, 5)
	freq := thresholdScore(float64(m.userMessageCount), 8, 1)
	rate := speakingRateScore(m.speakingRateWpm)
	return clampScore(float64(share*0.4) + float64(freq*0.35) + float64(rate*0.25))
}

func communicationRuleScore(m ruleMetrics) float64 {
	filler := thresholdScore(5-m.fillerRatio, 5, 0)
	structure := thresholdScore(float64(m.structureMarkerCount), 4, 0)
	rate := speakingRateScore(m.speakingRateWpm)
	return clampScore(float64(filler*0.35) + float64(structure*0.4) + float64(rate*0.25))
}

func recoveryScore(m ruleMetrics) float64 {
	if m.interruptRecoveryMs == nil {
		return 70
	}
	return thresholdScore(3000-*m.interruptRecoveryMs, 3000, 0)
}

func recoveryMetric(m ruleMetrics) any {
	if m.interruptRecoveryMs == nil {
		return "未被打断"
	}
	return *m.interruptRecoveryMs
}

func semanticNote(score *float64, withSemantic string) string {
	if score != nil {
		return withSemantic
	}
	return "规则引擎实算"
}

func lgdVisualDimension(in BuildReportInput) types.DimensionResult {
	if !in.VisualEnabled {
		return types.DimensionResult{
			Max: 100, Status: "not_enabled", Evidence: []types.Evidence{},
			Note: "本场未开启摄像头，视觉维度不参与评分，权重已按比例分摊至其余维度",
		}
	}
	eye, nervous := visualRatios(in.VisualStats)
	return types.DimensionResult{
		Score: visualScore(in.VisualStats), Max: 100, Status: "enabled", Evidence: []types.Evidence{},
		Metrics: map[string]any{"眼神接触": eye, "紧张占比": nervous},
	}
}

func lgdDimensions(in BuildReportInput, m ruleMetrics, sem *SemanticScores) map[string]types.DimensionResult {
	avgMs := 0.0
	if m.userMessageCount > 0 {
		avgMs = jsRound(m.userSpeakMs / float64(m.userMessageCount))
	}
	return map[string]types.DimensionResult{
		"content": {
			Score: blend(clampScore(
				float64(thresholdScore(float64(m.userMessageCount), 6, 1)*0.4)+
					float64(thresholdScore(float64(m.pushDiscussionCount), 3, 0)*0.3)+
					float64(thresholdScore(float64(m.structureMarkerCount), 3, 0)*0.3)), sem.Content),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "content", pushMarkers),
			Metrics:  map[string]any{"观点数": m.userMessageCount, "推动讨论次数": m.pushDiscussionCount, "结构标记数": m.structureMarkerCount},
			Note:     semanticNote(sem.Content, "规则引擎实算 + AI 语义分析"),
		},
		"teamwork": {
			Score: blend(clampScore(float64(thresholdScore(float64(m.responseCount), 4, 0)*0.6)+
				float64(thresholdScore(float64(m.consensusCount), 2, 0)*0.4)), sem.Teamwork),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "teamwork", responseMarkers),
			Metrics:  map[string]any{"回应他人次数": m.responseCount, "共识推进次数": m.consensusCount},
		},
		"structure": {
			Score:    blend(clampScore(thresholdScore(float64(m.structureMarkerCount), 5, 0)), sem.Structure),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "structure", structureMarkers),
			Metrics:  map[string]any{"框架性发言标记": m.structureMarkerCount},
		},
		"leadership": {
			Score: blend(clampScore(float64(thresholdScore(float64(m.inviteCount), 3, 0)*0.5)+
				float64(thresholdScore(float64(m.consensusCount), 2, 0)*0.5)), sem.Leadership),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "leadership", inviteMarkers),
			Metrics:  map[string]any{"邀请发言次数": m.inviteCount, "共识推进次数": m.consensusCount},
		},
		"stress": {
			Score: blend(clampScore(float64(recoveryScore(m)*0.6)+
				float64(thresholdScore(float64(m.interruptedCount), 0, 3)*0.4)), sem.Stress),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "stress", responseMarkers),
			Metrics:  map[string]any{"被打断次数": m.interruptedCount, "恢复时长ms": recoveryMetric(m)},
		},
		"communication": communicationDimension(in, m, sem),
		"voice": {
			Score:    voiceRuleScore(m),
			Max:      100,
			Evidence: []types.Evidence{},
			Metrics: map[string]any{
				"话语权占比":    percent(m.voiceShareByTime),
				"发言总时长ms":  m.userSpeakMs,
				"发言频次":     m.userMessageCount,
				"单次平均时长ms": avgMs,
				"被打断次数":    m.interruptedCount,
			},
		},
		"visual": lgdVisualDimension(in),
	}
}

func communicationDimension(in BuildReportInput, m ruleMetrics, sem *SemanticScores) types.DimensionResult {
	return types.DimensionResult{
		Score:    blend(communicationRuleScore(m), sem.Communication),
		Max:      100,
		Evidence: evidenceFrom(in.Transcripts, "communication", structureMarkers),
		Metrics:  map[string]any{"口头禅占比": percent(m.fillerRatio), "语速字每分": m.speakingRateWpm},
	}
}

func voiceVisualDimension(in BuildReportInput, m ruleMetrics) types.DimensionResult {
	voice := voiceRuleScore(m)
	if !in.VisualEnabled {
		return types.DimensionResult{
			Score: voice, Max: 100, Status: "not_enabled", Evidence: []types.Evidence{},
			Note:    "本场未开启摄像头，仅评估语音表现，视觉权重已按比例分摊",
			Metrics: map[string]any{"话语权占比": percent(m.voiceShareByTime), "语速字每分": m.speakingRateWpm},
		}
	}
	eye, _ := visualRatios(in.VisualStats)
	return types.DimensionResult{
		Score: clampScore(float64(voice*0.6) + float64(visualScore(in.VisualStats)*0.4)),
		Max:   100, Status: "enabled", Evidence: []types.Evidence{},
		Metrics: map[string]any{"话语权占比": percent(m.voiceShareByTime), "眼神接触": eye},
	}
}

func starMarkerLabel(present bool) string {
	if present {
		return "有"
	}
	return "缺"
}

func panelDimensions(in BuildReportInput, m ruleMetrics, sem *SemanticScores) map[string]types.DimensionResult {
	starRule := clampScore((float64(m.starCount) / 4) * 100)
	return map[string]types.DimensionResult{
		"jobFit": {
			Score: blend(clampScore(float64(thresholdScore(float64(m.userMessageCount), 6, 1)*0.4)+
				float64(starRule*0.6)), sem.JobFit),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "jobFit", starActionMarkers),
			Metrics:  map[string]any{"回答条数": m.userMessageCount, "STAR完整度": strconv.Itoa(m.starCount) + "/4"},
			Note:     semanticNote(sem.JobFit, "面试官逐题评分 + AI 语义分析"),
		},
		"analysis": {
			Score:    blend(clampScore(thresholdScore(float64(m.structureMarkerCount), 5, 0)), sem.Analysis),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "analysis", structureMarkers),
			Metrics:  map[string]any{"结构化标记": m.structureMarkerCount},
		},
		"star": {
			Score:    blend(starRule, sem.Star),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "star", starResultMarkers),
			Metrics: map[string]any{
				"情境": starMarkerLabel(m.star.situation),
				"任务": starMarkerLabel(m.star.task),
				"行动": starMarkerLabel(m.star.action),
				"结果": starMarkerLabel(m.star.result),
			},
		},
		"communication": communicationDimension(in, m, sem),
		"growth": {
			Score: blend(clampScore(float64(thresholdScore(float64(m.userMessageCount), 5, 1)*0.5)+
				float64(starRule*0.5)), sem.Growth),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "growth", starResultMarkers),
			Metrics:  map[string]any{"成长类回答条数": m.userMessageCount},
		},
		"motivation": {
			Score:    blend(clampScore(float64(thresholdScore(float64(m.consensusCount+m.inviteCount), 3, 0)*0.5)+50*0.5), sem.Motivation),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "motivation", motivationMarkers),
			Metrics:  map[string]any{"动机表达标记": m.consensusCount + m.inviteCount},
		},
		"resilience": {
			Score: blend(clampScore(float64(recoveryScore(m)*0.6)+
				float64(thresholdScore(float64(m.userMessageCount), 5, 1)*0.4)), sem.Resilience),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "resilience", responseMarkers),
			Metrics:  map[string]any{"追问后回应次数": m.responseCount, "恢复时长ms": recoveryMetric(m)},
		},
		"questions": {
			Score:    blend(clampScore(thresholdScore(float64(m.questionCount), 3, 0)), sem.Questions),
			Max:      100,
			Evidence: evidenceFrom(in.Transcripts, "questions", questionMarkers),
			Metrics:  map[string]any{"反问问题数": m.questionCount},
		},
		"voiceVisual": voiceVisualDimension(in, m),
	}
}

var suggestionByDimension = map[string]string{
	"content":       "观点要更具体：每个结论后面补一条数据或一个具体场景，避免只给判断。",
	"teamwork":      "多回应他人：先复述对方要点，再给出你的补充或不同意见，让讨论真正接上。",
	"structure":     "主动搭框架：开场先给出讨论结构和时间分配，讨论中做阶段小结。",
	"leadership":    "有效推动而非强势主导：用提问把沉默的人拉进来，用共识句收束分歧。",
	"stress":        "被质疑时先接住再回应：承认对方合理的部分，再给出你的依据，不要急着反驳。",
	"communication": "减少口头禅，控制语速：把「嗯、那个、就是」换成停顿，句子说完整。",
	"voice":         "提高话语权占比：发言次数偏少或单次过短，试着每次多说一层理由。",
	"visual":        "镜头前保持目光接触，减少低头看稿，坐姿稳定。",
	"jobFit":        "回答要贴岗位：把经历里的动作和岗位的关键能力一一对应起来。",
	"analysis":      "结论先行：先给判断，再分层给依据，最后收一句总结。",
	"star":          "用 STAR 讲经历：情境、任务、行动、结果四段齐全，结果要量化。",
	"growth":        "成长类问题要给具体例子：学过什么、怎么学的、带来了什么变化。",
	"motivation":    "动机要落到具体：为什么是这家公司、这个岗位，以及你三年内的规划。",
	"resilience":    "被追问时保持主线：先回答问题本身，再补充背景，不要跑题。",
	"questions":     "反问要体现思考：问业务难点、团队现状或岗位的衡量标准，别问官网能查到的。",
	"voiceVisual":   "注意语速与停顿，镜头前保持目光接触与稳定坐姿。",
}

func buildSuggestions(dimensions map[string]types.DimensionResult, order []string) []string {
	ranked := make([]string, 0, len(order))
	for _, key := range order {
		if dimensions[key].Status != "not_enabled" {
			ranked = append(ranked, key)
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return dimensions[ranked[i]].Score < dimensions[ranked[j]].Score
	})
	out := make([]string, 0, 4)
	for _, key := range ranked {
		if suggestion := suggestionByDimension[key]; suggestion != "" {
			out = append(out, suggestion)
			if len(out) == 4 {
				break
			}
		}
	}
	if len(out) == 0 {
		out = append(out, "本场数据不足，建议完整参与一次再来查看报告。")
	}
	return out
}
