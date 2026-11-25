package engine

import (
	"maps"
	"math"
	"slices"
	"sort"
)

var lgdWeights = map[string]float64{
	"content": 20, "teamwork": 20, "structure": 15, "leadership": 15,
	"stress": 10, "communication": 10, "voice": 8, "visual": 2,
}

var panelWeights = map[string]float64{
	"jobFit": 25, "analysis": 15, "star": 15, "communication": 10, "growth": 10,
	"motivation": 10, "resilience": 10, "questions": 3, "voiceVisual": 2,
}

var lgdOrder = []string{
	"content", "teamwork", "structure", "leadership", "stress", "communication", "voice", "visual",
}

var panelOrder = []string{
	"jobFit", "analysis", "star", "communication", "growth", "motivation", "resilience", "questions", "voiceVisual",
}

func dimensionOrder(format string) []string {
	if format == "panel" {
		return panelOrder
	}
	return lgdOrder
}

func excludedDimensions(format string, visualEnabled bool) []string {
	if visualEnabled {
		return nil
	}
	if format == "panel" {
		return []string{"voiceVisual"}
	}
	return []string{"visual"}
}

// orderedKeys 恢复 TS 报告内置维度的插入顺序，额外维度按键排序。
func orderedKeys[V any](values map[string]V, order []string) []string {
	keys := make([]string, 0, len(values))
	for _, key := range order {
		if _, ok := values[key]; ok {
			keys = append(keys, key)
		}
	}
	extra := len(keys)
	if extra != len(values) {
		for key := range values {
			if !slices.Contains(order, key) {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys[extra:])
	}
	return keys
}

type band struct {
	min, max float64
	label    string
	advice   string
}

var scoreBands = [...]band{
	{90, 100, "优秀", "表现突出，可直接进入下一轮"},
	{80, 89, "良好", "整体达标，个别维度仍有提升空间"},
	{70, 79, "合格", "基本达标，需要在弱项上刻意练习"},
	{60, 69, "待提升", "存在明显短板，建议针对弱项专项训练"},
	{0, 59, "重点改进", "需要系统性准备后再来一场"},
}

func scoreBand(score float64) band {
	s := clampScore(score)
	for _, b := range scoreBands {
		if s >= b.min && s <= b.max {
			return b
		}
	}
	return scoreBands[len(scoreBands)-1]
}

func isFinite(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}

// jsRound 向正无穷舍入半整数。比较小数部分，避免 floor(x+0.5)
// 中的浮点加法把紧邻半整数的输入提前进位。
func jsRound(x float64) float64 {
	floor := math.Floor(x)
	if x-floor >= 0.5 {
		floor++
	}
	if floor == 0 {
		return math.Copysign(0, x)
	}
	return floor
}

func clampScore(value float64) float64 {
	if !isFinite(value) {
		return 0
	}
	return math.Max(0, math.Min(100, jsRound(value)))
}

func computeOverall(scores, weights map[string]float64, order []string) float64 {
	var total, weightSum float64
	for _, key := range order {
		weight := weights[key]
		if weight == 0 || math.IsNaN(weight) {
			continue
		}
		// 转换确保乘法先舍入，不能与加法融合成 FMA。
		total += float64(clampScore(scores[key]) * weight)
		weightSum += weight
	}
	if weightSum <= 0 {
		return 0
	}
	return clampScore(total / weightSum)
}

// normalizeWeights 整数化并保证合计恰好 100（最大余数法）。
func normalizeWeights(weights map[string]float64, order []string) map[string]float64 {
	type remainder struct {
		key   string
		floor float64
		rest  float64
	}
	out := make(map[string]float64, len(weights))
	var sum float64
	for _, key := range order {
		out[key] = 0
		if w := weights[key]; isFinite(w) && w > 0 {
			sum += w
		}
	}
	if sum <= 0 {
		return out
	}

	scaled := make([]remainder, 0, len(weights))
	var assigned float64
	for _, key := range order {
		if w := weights[key]; isFinite(w) && w > 0 {
			exact := (w / sum) * 100
			floor := math.Floor(exact)
			scaled = append(scaled, remainder{key: key, floor: floor, rest: exact - floor})
			assigned += floor
		}
	}
	// 并列时沿用 TS Object.entries 的次序，不能遍历 Go map 决定先后。
	sort.SliceStable(scaled, func(i, j int) bool { return scaled[i].rest > scaled[j].rest })
	for _, s := range scaled {
		if assigned < 100 {
			s.floor++
			assigned++
		}
		out[s.key] = s.floor
	}
	return out
}

func redistribute(weights map[string]float64, order, excluded []string) map[string]float64 {
	kept := make(map[string]float64, len(weights))
	var sum float64
	for _, key := range order {
		w := weights[key]
		if slices.Contains(excluded, key) {
			w = 0
		}
		kept[key] = w
		sum += w
	}
	if sum <= 0 {
		return kept
	}
	for _, key := range order {
		if w := kept[key]; w != 0 {
			kept[key] = (w / sum) * 100
		}
	}
	return kept
}

var jobFamilyTuning = map[string]map[string]float64{
	"tech":       {"jobFit": 5, "analysis": 3, "star": -2, "communication": -2, "growth": -2, "motivation": -2},
	"product":    {"jobFit": 3, "analysis": 2, "communication": 2, "star": -3, "questions": -2, "growth": -2},
	"finance":    {"jobFit": 5, "analysis": 3, "resilience": 2, "star": -4, "growth": -3, "questions": -3},
	"supply":     {"jobFit": 4, "analysis": 2, "resilience": 2, "star": -3, "questions": -2, "growth": -3},
	"consulting": {"analysis": 5, "communication": 3, "jobFit": 2, "star": -4, "growth": -3, "questions": -3},
	"marketing":  {"communication": 4, "motivation": 3, "jobFit": 2, "analysis": -3, "star": -3, "questions": -3},
	"hr":         {"motivation": 4, "communication": 3, "growth": 2, "analysis": -3, "star": -3, "questions": -3},
	"general":    {},
}

var levelTuning = map[string]map[string]float64{
	"intern": {"growth": 5, "motivation": 3, "jobFit": -4, "star": -4},
	"junior": {"growth": 3, "jobFit": 2, "star": -3, "leadership": -2},
	"senior": {"jobFit": 4, "star": 3, "analysis": 2, "growth": -5, "motivation": -4},
	"lead":   {"jobFit": 5, "star": 3, "analysis": 3, "growth": -6, "motivation": -5},
}

type weightOptions struct {
	jobFamily, level string
	overrides        map[string]float64
	excluded         []string
}

func applyDeltas(weights, deltas map[string]float64) {
	for key, d := range deltas {
		if w, ok := weights[key]; ok {
			weights[key] = math.Max(0, w+d)
		}
	}
}

func applyOverrides(weights, overrides map[string]float64, order []string) {
	if len(overrides) == 0 {
		return
	}
	rest := make([]string, 0, len(weights))
	var fixedSum, restSum float64
	for _, key := range order {
		if v, ok := overrides[key]; ok {
			weights[key] = math.Max(0, v)
			fixedSum += weights[key]
		} else {
			rest = append(rest, key)
			restSum += weights[key]
		}
	}
	if len(rest) == len(weights) {
		return
	}
	target := math.Max(0, 100-fixedSum)
	for _, key := range rest {
		if restSum <= 0 {
			weights[key] = target / float64(len(rest))
		} else {
			weights[key] = (weights[key] / restSum) * target
		}
	}
}

func weightsFor(format string, options weightOptions) map[string]float64 {
	base := lgdWeights
	if format == "panel" {
		base = panelWeights
	}
	weights := maps.Clone(base)
	order := dimensionOrder(format)
	applyDeltas(weights, jobFamilyTuning[options.jobFamily])
	applyDeltas(weights, levelTuning[options.level])
	applyOverrides(weights, options.overrides, order)
	if len(options.excluded) != 0 {
		weights = redistribute(weights, order, options.excluded)
	}
	return normalizeWeights(weights, order)
}
