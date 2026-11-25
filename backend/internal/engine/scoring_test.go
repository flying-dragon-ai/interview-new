package engine

import (
	"maps"
	"math"
	"testing"
)

func sumWeights(weights map[string]float64) float64 {
	var sum float64
	for _, w := range weights {
		sum += w
	}
	return sum
}

func TestWeightsFor(t *testing.T) {
	for _, tt := range []struct {
		name, format string
		options      weightOptions
		want         map[string]float64
	}{
		{"lgd standard", "lgd", weightOptions{}, wantLGDWeights},
		{"panel standard", "panel", weightOptions{}, wantPanelWeights},
		{"lgd voice-only", "lgd", weightOptions{excluded: []string{"visual"}}, wantLGDVoiceWeights},
		{"panel voice-only", "panel", weightOptions{excluded: []string{"voiceVisual"}}, wantPanelVoiceWeights},
		{"panel job family and level", "panel", weightOptions{jobFamily: "tech", level: "senior"}, map[string]float64{
			"jobFit": 34, "analysis": 20, "star": 16, "communication": 8, "growth": 3,
			"motivation": 4, "resilience": 10, "questions": 3, "voiceVisual": 2,
		}},
		{"panel job family, level and override", "panel", weightOptions{jobFamily: "tech", level: "senior", overrides: map[string]float64{"jobFit": 30}}, map[string]float64{
			"jobFit": 30, "analysis": 21, "star": 17, "communication": 9, "growth": 3,
			"motivation": 4, "resilience": 11, "questions": 3, "voiceVisual": 2,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := weightsFor(tt.format, tt.options)
			if !maps.Equal(got, tt.want) || sumWeights(got) != 100 {
				t.Errorf("weights = %v, want %v with sum 100", got, tt.want)
			}
		})
	}
	if !maps.Equal(lgdWeights, wantLGDWeights) || !maps.Equal(panelWeights, wantPanelWeights) || sumWeights(lgdWeights) != 100 || sumWeights(panelWeights) != 100 {
		t.Errorf("standard weights: lgd = %v, panel = %v", lgdWeights, panelWeights)
	}
}

func TestRedistribute(t *testing.T) {
	for _, tt := range []struct {
		format, excluded string
		weights          map[string]float64
	}{
		{"lgd", "visual", wantLGDWeights},
		{"panel", "voiceVisual", wantPanelWeights},
	} {
		t.Run(tt.format, func(t *testing.T) {
			got := redistribute(tt.weights, dimensionOrder(tt.format), []string{tt.excluded})
			if got[tt.excluded] != 0 || math.Abs(sumWeights(got)-100) > 0.001 {
				t.Errorf("redistributed weights = %v, want %s at zero, sum near 100", got, tt.excluded)
			}
			for id, w := range tt.weights {
				if id != tt.excluded && math.Abs(got[id]-w/0.98) > 1e-12 {
					t.Errorf("%s = %v, want %v", id, got[id], w/0.98)
				}
			}
		})
	}
}

func TestNormalizeWeightsStableRemainders(t *testing.T) {
	weights := map[string]float64{"b": 1, "a": 1, "c": 1, "d": math.NaN(), "e": -1}
	want := map[string]float64{"b": 34, "a": 33, "c": 33, "d": 0, "e": 0}
	if got := normalizeWeights(weights, []string{"b", "a", "c", "d", "e"}); !maps.Equal(got, want) {
		t.Errorf("normalize = %v, want %v", got, want)
	}
}

func TestComputeOverall(t *testing.T) {
	all := func(score float64) map[string]float64 {
		scores := make(map[string]float64, len(wantLGDWeights))
		for id := range wantLGDWeights {
			scores[id] = score
		}
		return scores
	}
	for _, tt := range []struct {
		name            string
		scores, weights map[string]float64
		want            float64
	}{
		{"perfect", all(100), wantLGDWeights, 100},
		{"zero", all(0), wantLGDWeights, 0},
		{"weighted sum rounds up", map[string]float64{"content": 80, "teamwork": 60, "structure": 70, "leadership": 50, "stress": 90, "communication": 75, "voice": 65, "visual": 40}, wantLGDWeights, 69},
		{"round each score before weighting", map[string]float64{"content": 0.5}, map[string]float64{"content": 1, "teamwork": 1}, 1},
		{"skip zero weights and keep missing or nonfinite as zero", map[string]float64{"content": 90, "teamwork": math.Inf(1), "leadership": 100}, map[string]float64{"content": 2, "teamwork": 1, "stress": 1, "leadership": 0}, 45},
		{"no positive weight sum", all(100), map[string]float64{"content": 0}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := computeOverall(tt.scores, tt.weights, orderedKeys(tt.weights, lgdOrder)); got != tt.want {
				t.Errorf("overall = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScoreBand(t *testing.T) {
	const excellent = "表现突出，可直接进入下一轮"
	const good = "整体达标，个别维度仍有提升空间"
	const pass = "基本达标，需要在弱项上刻意练习"
	const improve = "存在明显短板，建议针对弱项专项训练"
	const focus = "需要系统性准备后再来一场"
	for _, tt := range []struct {
		score         float64
		label, advice string
	}{
		{95, "优秀", excellent}, {90, "优秀", excellent}, {89.5, "优秀", excellent},
		{89, "良好", good}, {80, "良好", good}, {79, "合格", pass}, {70, "合格", pass},
		{69, "待提升", improve}, {60, "待提升", improve}, {59, "重点改进", focus},
		{0, "重点改进", focus}, {math.NaN(), "重点改进", focus},
	} {
		b := scoreBand(tt.score)
		if b.label != tt.label || b.advice != tt.advice {
			t.Errorf("scoreBand(%v) = %q/%q, want %q/%q", tt.score, b.label, b.advice, tt.label, tt.advice)
		}
	}
}

func TestClampScore(t *testing.T) {
	for _, tt := range []struct{ x, want float64 }{
		{-5, 0}, {105, 100}, {73.4, 73}, {73.5, 74}, {math.Inf(-1), 0},
	} {
		if got := clampScore(tt.x); got != tt.want {
			t.Errorf("clampScore(%v) = %v, want %v", tt.x, got, tt.want)
		}
	}
}

func TestJSRound(t *testing.T) {
	for _, tt := range []struct{ x, want float64 }{
		{math.Nextafter(0.5, 0), 0}, {0.5, 1}, {-0.5, math.Copysign(0, -1)},
		{-1.5, -1}, {math.Nextafter(-1.5, math.Inf(-1)), -2}, {4503599627370497, 4503599627370497},
	} {
		if got := jsRound(tt.x); got != tt.want || math.Signbit(got) != math.Signbit(tt.want) {
			t.Errorf("jsRound(%v) = %v, want %v", tt.x, got, tt.want)
		}
	}
}
