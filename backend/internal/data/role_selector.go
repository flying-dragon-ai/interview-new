package data

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"interview/backend/internal/types"
)

// DefaultPanelSize 是结构化单面的默认面试官人数。
const DefaultPanelSize = 2

// SelectionViolation 描述一条角色分配校验错误。
type SelectionViolation struct {
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// ResolveRoleCards 解析自选候选人 ID，保留顺序和重复项，过滤未知 ID。
// 它不抽卡，也不补位。空结果序列化为 []，与 TS 持久化到 sessions.roles 的形状一致。
func ResolveRoleCards(ids []string) []types.RoleCard {
	cards := make([]types.RoleCard, 0, len(ids))
	for _, id := range ids {
		if card := FindRoleCard(id); card != nil {
			cards = append(cards, *card)
		}
	}
	return cards
}

// CreateRNG 返回与 TS createRng 相同的 Mulberry32 序列。uint32 运算自然回绕，
// 对应 TS 的有符号位运算、无符号右移与 Math.imul 的低 32 位结果。
func CreateRNG(seed int64) func() float64 {
	a := uint32(seed)
	return func() float64 {
		a += 0x6d2b79f5
		t := (a ^ (a >> 15)) * (1 | a)
		t = (t + (t^(t>>7))*(61|t)) ^ t
		return float64(t^(t>>14)) / 4294967296
	}
}

func isHighConflict(card *types.RoleCard) bool {
	return card.Persona.ConflictLevel == "high"
}

func isHighCoop(card *types.RoleCard) bool {
	return card.Persona.CooperationLevel >= 0.7
}

func isNeutral(card *types.RoleCard) bool {
	return !isHighConflict(card) && !isHighCoop(card)
}

// ValidateSelection 校验 3 张群面候选人卡的音色、形象、策略及性格互补。
func ValidateSelection(cards []types.RoleCard) []SelectionViolation {
	if len(cards) != 3 {
		return []SelectionViolation{{Rule: "count", Message: "每场必须选择 3 个角色"}}
	}
	violations := appendVoiceViolations([]SelectionViolation{}, cards, "3 个角色")
	if hasDuplicate(cards, func(c types.RoleCard) string { return c.Avatar.PresetID }) {
		violations = append(violations, SelectionViolation{"avatar_unique", "3 个角色形象不能重复"})
	}
	if hasDuplicate(cards, func(c types.RoleCard) string { return c.Persona.ConflictStrategy }) {
		violations = append(violations, SelectionViolation{"strategy_unique", "3 个角色发言策略不能重复"})
	}
	highConflict, highCoop, neutral := false, false, false
	for i := range cards {
		card := &cards[i]
		highConflict = highConflict || isHighConflict(card)
		highCoop = highCoop || isHighCoop(card)
		neutral = neutral || isNeutral(card)
	}
	if !highConflict || !highCoop || !neutral {
		violations = append(violations, SelectionViolation{"personality_mix", "性格需互补：1 高冲突 + 1 高协作 + 1 中立"})
	}
	return violations
}

// ValidatePanelSelection 校验 2 或 3 位面试官的音色与形象，不校验性格及策略。
// 可选 expected 表示所选的确切人数。
func ValidatePanelSelection(cards []types.RoleCard, expected ...int) []SelectionViolation {
	if len(cards) != 2 && len(cards) != 3 {
		return []SelectionViolation{{Rule: "count", Message: "结构化单面需选择 2 或 3 位面试官（默认 2）"}}
	}
	if len(expected) > 0 && len(cards) != expected[0] {
		return []SelectionViolation{{Rule: "count", Message: fmt.Sprintf("结构化单面需选择 %d 位面试官", expected[0])}}
	}
	violations := appendVoiceViolations([]SelectionViolation{}, cards, "面试官")
	if hasDuplicate(cards, func(c types.RoleCard) string { return c.Avatar.PresetID }) {
		violations = append(violations, SelectionViolation{"avatar_unique", "面试官形象不能重复"})
	}
	return violations
}

func hasDuplicate(cards []types.RoleCard, key func(types.RoleCard) string) bool {
	seen := make(map[string]bool, len(cards))
	for _, card := range cards {
		k := key(card)
		if seen[k] {
			return true
		}
		seen[k] = true
	}
	return false
}

func appendVoiceViolations(violations []SelectionViolation, cards []types.RoleCard, who string) []SelectionViolation {
	if hasDuplicate(cards, func(c types.RoleCard) string { return c.Voice.VoiceID }) {
		return append(violations, SelectionViolation{"voice_unique", who + "音色不能重复"})
	}
	if hasDuplicate(cards, func(c types.RoleCard) string { return realtimeVoiceID(c.Voice) }) {
		return append(violations, SelectionViolation{
			Rule:    "realtime_voice_unique",
			Message: who + "解析后的实时音色重复。换复刻音色时直接替换 voice id，并保证每人不同",
		})
	}
	return violations
}

// realtimeVoiceID 移植 src/services/voiceBinding.ts 中选择约束所需的音色解析。
// 系统音色与复刻音色均原样返回，只映射 Realtime 不接受的旧 TTS 音色。
func realtimeVoiceID(voice types.RoleVoice) string {
	if explicit := trimJSWhitespace(voice.RealtimeVoiceID); explicit != "" {
		return explicit
	}
	switch id := trimJSWhitespace(voice.VoiceID); id {
	case "shuangkuainansheng":
		return "yuanqinansheng"
	case "ganliannvsheng":
		return "elegantgentle-female"
	default:
		return id
	}
}

func shuffledRoleCards(random func() float64) []*types.RoleCard {
	pool := make([]*types.RoleCard, len(RoleCards))
	for i := range RoleCards {
		pool[i] = &RoleCards[i]
	}
	for i := len(pool) - 1; i > 0; i-- {
		j := int(random() * float64(i+1)) // random 非负，截断等价于 Math.floor。
		pool[i], pool[j] = pool[j], pool[i]
	}
	return pool
}

func filterCards(cards []*types.RoleCard, keep func(*types.RoleCard) bool) []*types.RoleCard {
	out := make([]*types.RoleCard, 0, len(cards))
	for _, card := range cards {
		if keep(card) {
			out = append(out, card)
		}
	}
	return out
}

func pickCard(cards []*types.RoleCard, random func() float64) *types.RoleCard {
	if len(cards) == 0 {
		return nil
	}
	return cards[int(random()*float64(len(cards)))]
}

// AutoSelectPanel 随机分配面试官，优先同行业，音色和形象不重复。
func AutoSelectPanel(industry string, count ...int) []types.RoleCard {
	return autoSelectPanel(industry, rand.Float64, count)
}

// AutoSelectPanelWithSeed 按 TS seed 复现面试官组合。
func AutoSelectPanelWithSeed(industry string, seed int64, count ...int) []types.RoleCard {
	return autoSelectPanel(industry, CreateRNG(seed), count)
}

func autoSelectPanel(industry string, random func() float64, count []int) []types.RoleCard {
	size := DefaultPanelSize
	if len(count) > 0 {
		size = count[0]
	}
	pool := shuffledRoleCards(random)
	ordered := filterCards(pool, func(c *types.RoleCard) bool { return c.Industry == industry })
	ordered = append(ordered, filterCards(pool, func(c *types.RoleCard) bool { return c.Industry != industry })...)
	chosen := make([]types.RoleCard, 0, len(pool))
	usedVoices, usedAvatars, usedHeard := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, card := range ordered {
		if len(chosen) >= size {
			break
		}
		voice, avatar, heard := card.Voice.VoiceID, card.Avatar.PresetID, realtimeVoiceID(card.Voice)
		if usedVoices[voice] || usedAvatars[avatar] || usedHeard[heard] {
			continue
		}
		chosen = append(chosen, *card)
		usedVoices[voice], usedAvatars[avatar], usedHeard[heard] = true, true, true
	}
	return chosen
}

// AutoSelectRoles 随机分配 3 张群面卡（高冲突、高协作、中立）。
func AutoSelectRoles(industry string) []types.RoleCard {
	return autoSelectRoles(industry, rand.Float64)
}

// AutoSelectRolesWithSeed 按 TS seed 复现群面组合。
func AutoSelectRolesWithSeed(industry string, seed int64) []types.RoleCard {
	return autoSelectRoles(industry, CreateRNG(seed))
}

func autoSelectRoles(industry string, random func() float64) []types.RoleCard {
	pool := shuffledRoleCards(random)
	sameIndustry := filterCards(pool, func(c *types.RoleCard) bool { return c.Industry == industry })
	highConflict := filterCards(pool, isHighConflict)
	highCoop := filterCards(pool, isHighCoop)
	neutral := filterCards(pool, isNeutral)

	chosen := make([]types.RoleCard, 0, 3)
	usedCards := map[*types.RoleCard]bool{}
	usedVoices, usedAvatars, usedStrategies := map[string]bool{}, map[string]bool{}, map[string]bool{}
	tryAdd := func(candidates []*types.RoleCard) bool {
		filtered := filterCards(candidates, func(c *types.RoleCard) bool {
			return !usedCards[c] && !usedVoices[c.Voice.VoiceID] && !usedAvatars[c.Avatar.PresetID] && !usedStrategies[c.Persona.ConflictStrategy]
		})
		c := pickCard(filtered, random)
		if c == nil {
			return false
		}
		chosen = append(chosen, *c)
		usedCards[c] = true
		usedVoices[c.Voice.VoiceID] = true
		usedAvatars[c.Avatar.PresetID] = true
		usedStrategies[c.Persona.ConflictStrategy] = true
		return true
	}

	// 先选高冲突卡，优先同行业；无高冲突时尝试任意同行业或任意卡。
	if !tryAdd(filterCards(sameIndustry, isHighConflict)) && !tryAdd(highConflict) && !tryAdd(sameIndustry) {
		tryAdd(pool)
	}
	if !tryAdd(highCoop) {
		tryAdd(pool)
	}
	if !tryAdd(neutral) {
		tryAdd(pool)
	}

	// 未命中同行业时从后往前尝试替换，只接受通过完整校验的组合。
	if industry != "" && !slices.ContainsFunc(chosen, func(c types.RoleCard) bool { return c.Industry == industry }) {
		if replacement := pickCard(sameIndustry, random); replacement != nil {
			for i := len(chosen) - 1; i >= 0; i-- {
				trial := slices.Clone(chosen)
				trial[i] = *replacement
				if len(ValidateSelection(trial)) == 0 {
					return trial
				}
			}
		}
	}
	return chosen
}
