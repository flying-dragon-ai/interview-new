package engine

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"interview/backend/internal/types"
)

type starFlags struct {
	situation, task, action, result bool
}

type timeBucket struct {
	bucketStartMs float64
	userChars     int
}

type ruleMetrics struct {
	userMessageCount, totalMessageCount int
	userSpeakMs, totalSpeakMs           float64
	voiceShareByTime, voiceShareByCount float64
	fillerCount                         int
	fillerRatio, speakingRateWpm        float64
	interruptedCount                    int
	interruptRecoveryMs                 *float64
	responseCount, pushDiscussionCount  int
	structureMarkerCount, questionCount int
	inviteCount, consensusCount         int
	star                                starFlags
	starCount                           int
	timeDistribution                    []timeBucket
}

var fillerWords = []string{"嗯", "啊", "呃", "那个", "就是", "然后", "这个", "怎么说"}
var responseMarkers = []string{"同意", "赞同", "补充", "质疑", "回应", "反对", "认可", "支持", "你说得对", "我理解"}
var pushMarkers = []string{"首先", "第一", "第二", "第三", "框架", "建议", "总结", "应该", "接下来", "角度", "我提议"}
var structureMarkers = []string{"首先", "其次", "最后", "第一", "第二", "第三", "综上", "方面", "要点", "一方面", "另一方面"}
var inviteMarkers = []string{"你怎么看", "你觉得", "请", "想听听", "有没有补充", "大家"}
var consensusMarkers = []string{"达成一致", "共识", "就按这个", "我们统一", "折中", "各让一步"}
var starSituationMarkers = []string{"当时", "背景", "那段时间", "项目初期", "在…的时候", "场景"}
var starTaskMarkers = []string{"目标", "任务", "负责", "要求", "需要我", "指标"}
var starActionMarkers = []string{"我做了", "我负责", "我推动", "我设计", "我协调", "具体做法", "于是"}
var starResultMarkers = []string{"结果", "最终", "提升了", "降低了", "增长了", "%", "数据", "复盘"}
var questionMarkers = []string{"？", "?"}
var motivationMarkers = []string{"希望", "想做", "规划", "长期", "认同"}

func countMarkers(text string, markers []string) int {
	n := 0
	for _, marker := range markers {
		n += strings.Count(text, marker)
	}
	return n
}

func hasMarker(text string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// jsSpace 对齐 ECMAScript 的 trim 和 \s（含 BOM，不含 U+0085）。
func jsSpace(r rune) bool {
	return (r >= '\t' && r <= '\r') || (r >= '\u2000' && r <= '\u200a') ||
		r == ' ' || r == '\u00a0' || r == '\u1680' || r == '\u2028' || r == '\u2029' ||
		r == '\u202f' || r == '\u205f' || r == '\u3000' || r == '\ufeff'
}

func codeUnits(r rune) int {
	if r > '\uffff' {
		return 2
	}
	return 1
}

func utf16Length(s string, skipSpace bool) int {
	n := 0
	for _, r := range s {
		if !skipSpace || !jsSpace(r) {
			n += codeUnits(r)
		}
	}
	return n
}

// prefixUTF16 对齐 JS slice(0, limit) 的 UTF-16 边界。切到半个代理对时，
// Go JSON 不能输出孤立的代理码元，用替换字符表示该码元。
func prefixUTF16(s string, limit int) string {
	for i, r := range s {
		if limit == 0 {
			return s[:i]
		}
		limit -= codeUnits(r)
		if limit < 0 {
			return s[:i] + "\ufffd"
		}
	}
	return s
}

func speakMsOf(msg types.Message, charCount int) float64 {
	if msg.StartMs != nil && msg.EndMs != nil && *msg.EndMs > *msg.StartMs {
		return *msg.EndMs - *msg.StartMs
	}
	return math.Max(800, float64(charCount)*180)
}

func startMsOf(msg types.Message) float64 {
	if msg.StartMs != nil {
		return *msg.StartMs
	}
	return float64(msg.Timestamp)
}

func evidenceTimestamp(ms float64) int64 {
	// Evidence.TimestampMs 是 int64；计算与排序中仍保留原始精度。
	switch {
	case math.IsNaN(ms):
		return 0
	case ms >= float64(math.MaxInt64):
		return math.MaxInt64
	case ms <= float64(math.MinInt64):
		return math.MinInt64
	default:
		return int64(ms)
	}
}

func computeRuleMetrics(transcripts []types.Message, events []types.GameEvent, sessionStartAt int64) ruleMetrics {
	const bucketWidth = 5 * 60 * 1000
	var m ruleMetrics
	userMsgs := make([]types.Message, 0, len(transcripts))
	userTexts := make([]string, 0, len(transcripts))
	buckets := make(map[float64]int)
	for _, msg := range transcripts {
		if msg.Type != "message" || strings.TrimFunc(msg.Content, jsSpace) == "" {
			continue
		}
		text := msg.Content
		chars := utf16Length(text, false)
		ms := speakMsOf(msg, chars)
		m.totalMessageCount++
		m.totalSpeakMs += ms
		if msg.SenderID != "user" {
			continue
		}
		userMsgs = append(userMsgs, msg)
		userTexts = append(userTexts, text)
		m.userMessageCount++
		m.userSpeakMs += ms
		m.fillerCount += countMarkers(text, fillerWords)
		m.responseCount += countMarkers(text, responseMarkers)
		m.pushDiscussionCount += countMarkers(text, pushMarkers)
		m.structureMarkerCount += countMarkers(text, structureMarkers)
		m.questionCount += countMarkers(text, questionMarkers)
		m.inviteCount += countMarkers(text, inviteMarkers)
		m.consensusCount += countMarkers(text, consensusMarkers)
		rel := startMsOf(msg) - float64(sessionStartAt)
		bucket := math.Max(0, math.Floor(rel/bucketWidth)) * 5 * 60 * 1000
		buckets[bucket] = buckets[bucket] + chars
	}

	userText := strings.Join(userTexts, "\n")
	userChars := utf16Length(userText, true)
	if m.userSpeakMs > 0 {
		m.speakingRateWpm = jsRound((float64(userChars) / m.userSpeakMs) * 60000)
	}
	if m.totalSpeakMs > 0 {
		m.voiceShareByTime = jsRound((m.userSpeakMs / m.totalSpeakMs) * 100)
	}
	if m.totalMessageCount > 0 {
		m.voiceShareByCount = jsRound((float64(m.userMessageCount) / float64(m.totalMessageCount)) * 100)
	}
	if userChars > 0 {
		m.fillerRatio = jsRound((float64(m.fillerCount)/float64(userChars))*1000) / 10
	}

	var gapSum float64
	gapCount := 0
	for _, ev := range events {
		if ev.EventType != "interrupt" || ev.Target != "user" {
			continue
		}
		m.interruptedCount++
		timestamp := float64(ev.TimestampMs)
		for _, msg := range userMsgs {
			if next := startMsOf(msg); next >= timestamp {
				gapSum += next - timestamp
				gapCount++
				break
			}
		}
	}
	if gapCount > 0 {
		recovery := jsRound(gapSum / float64(gapCount))
		m.interruptRecoveryMs = &recovery
	}

	m.star = starFlags{
		situation: hasMarker(userText, starSituationMarkers),
		task:      hasMarker(userText, starTaskMarkers),
		action:    hasMarker(userText, starActionMarkers),
		result:    hasMarker(userText, starResultMarkers),
	}
	for _, flag := range [...]bool{m.star.situation, m.star.task, m.star.action, m.star.result} {
		if flag {
			m.starCount++
		}
	}
	m.timeDistribution = make([]timeBucket, 0, len(buckets))
	for start, chars := range buckets {
		m.timeDistribution = append(m.timeDistribution, timeBucket{bucketStartMs: start, userChars: chars})
	}
	sort.Slice(m.timeDistribution, func(i, j int) bool {
		return m.timeDistribution[i].bucketStartMs < m.timeDistribution[j].bucketStartMs
	})
	return m
}

func thresholdScore(value, full, empty float64) float64 {
	if !isFinite(value) {
		return 0
	}
	return linearScore(value, full, empty)
}

func linearScore(value, full, empty float64) float64 {
	if value >= full {
		return 100
	}
	if value <= empty {
		return 0
	}
	return jsRound(((value - empty) / (full - empty)) * 100)
}

func jsNumberString(value float64) string {
	switch {
	case value == 0:
		return "0"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case math.Abs(value) < 1e-6 || math.Abs(value) >= 1e21:
		return strings.Replace(strconv.FormatFloat(value, 'e', -1, 64), "e-0", "e-", 1)
	default:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
}

func percent(value float64) string {
	return jsNumberString(value) + "%"
}
