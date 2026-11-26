package llmroute

import (
	"strings"
	"testing"

	"interview/backend/internal/data"
	"interview/backend/internal/types"
)

// 回归：题目文本必须去掉 markdown 符号（模型经常回 **加粗** 或 # 标题）。
func TestCleanTopicText(t *testing.T) {
	cases := map[string]string{
		"**群面题目**":            "群面题目",
		"# 标题\n正文":            "标题\n正文",
		"`代码` 与 > 引用":         "代码 与  引用",
		"  前后空白  ":            "前后空白",
		"":                     "",
		"***":                  "",
	}
	for in, want := range cases {
		if got := CleanTopicText(in); got != want {
			t.Fatalf("CleanTopicText(%q) = %q want %q", in, got, want)
		}
	}
}

// 回归：payload 字段读取必须容错（缺字段/类型错都回退默认值，不 panic）。
func TestTextFieldAndNumberField(t *testing.T) {
	p := map[string]any{
		"str":   "值",
		"num":   float64(3),
		"int":   7,
		"nan":   "not-a-number",
		"null":  nil,
		"empty": "",
	}
	if got := textField(p, "str", "fb"); got != "值" {
		t.Fatalf("textField str = %q", got)
	}
	if got := textField(p, "missing", "fb"); got != "fb" {
		t.Fatalf("缺字段应回退，得到 %q", got)
	}
	// 显式空串是「有值」，不回退（与 TS textField 一致）。
	if got := textField(p, "empty", "fb"); got != "" {
		t.Fatalf("显式空串不该回退，得到 %q", got)
	}
	if got := numberField(p, "num", 9); got != 3 {
		t.Fatalf("numberField num = %v", got)
	}
	// JSON 解码后数字恒为 float64；Go 原生 int 不是合法输入，必须回退。
	if got := numberField(p, "int", 9); got != 9 {
		t.Fatalf("Go int 不该被接受，得到 %v", got)
	}
	if got := numberField(p, "nan", 9); got != 9 {
		t.Fatalf("非数字应回退，得到 %v", got)
	}
	if got := numberField(p, "missing", 9); got != 9 {
		t.Fatalf("缺字段应回退，得到 %v", got)
	}
}

// 回归：NaN / Inf 不能被当成合法数值（JSON 里不存在，但 Go 侧可能从计算得到）。
func TestFiniteNumberRejectsNonFinite(t *testing.T) {
	inf := 1.0
	for i := 0; i < 2000; i++ {
		inf *= 10
	}
	if _, ok := finiteNumber(inf); ok {
		t.Fatal("Inf 应被拒绝")
	}
	if _, ok := finiteNumber("1.5"); ok {
		t.Fatal("字符串不应被当成数值")
	}
	if v, ok := finiteNumber(float64(2.5)); !ok || v != 2.5 {
		t.Fatalf("正常浮点应通过: %v %v", v, ok)
	}
}

// 回归：stringList 只收字符串元素，非数组/混合类型不 panic。
func TestStringList(t *testing.T) {
	if got := stringList([]any{"a", 1, "b", nil}); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("stringList 过滤不符: %v", got)
	}
	if got := stringList("not-an-array"); got != nil {
		t.Fatalf("非数组应回 nil，得到 %v", got)
	}
	if got := stringList(nil); got != nil {
		t.Fatalf("nil 应回 nil，得到 %v", got)
	}
}

// 回归：sliceStr 按 rune 截断，不能把中文切成半个字节。
func TestSliceStrRuneSafe(t *testing.T) {
	s := "群面模拟面试官"
	got := sliceStr(s, 3)
	if got != "群面模" {
		t.Fatalf("sliceStr 中文截断错误: %q", got)
	}
	if !strings.HasPrefix(s, got) {
		t.Fatal("截断结果不是原串前缀")
	}
	if sliceStr("abc", 10) != "abc" {
		t.Fatal("短串不该被改动")
	}
}

// 回归：已知角色卡 id 必须走服务端注册表，不能被客户端 payload 覆盖。
func TestResolveReplyCardPrefersRegistry(t *testing.T) {
	// 主持人卡：无论客户端传什么，都必须是服务端那张。
	card := ResolveReplyCard(map[string]any{
		"card": map[string]any{"id": data.HostCard.ID, "name": "伪造名字"},
	})
	if card == nil || card.ID != data.HostCard.ID {
		t.Fatalf("主持人卡未走注册表: %+v", card)
	}
	if card.Name != data.HostCard.Name {
		t.Fatalf("客户端覆盖了注册表卡名: %q", card.Name)
	}

	// 注册表里的候选人卡同理。
	known := data.FindRoleCard("candidate_1")
	if known == nil {
		t.Skip("注册表无 candidate_1，跳过")
	}
	card = ResolveReplyCard(map[string]any{
		"card": map[string]any{"id": "candidate_1", "name": "伪造"},
	})
	if card == nil || card.Name != known.Name {
		t.Fatalf("注册表卡被客户端覆盖: %+v", card)
	}
}

// 回归：动态卡缺 id 或 name 必须拒绝（否则会生成一张无名角色）。
func TestSanitizeCardRejectsIncomplete(t *testing.T) {
	if c := sanitizeCard(map[string]any{"name": "只有名字"}); c != nil {
		t.Fatalf("缺 id 应拒绝，得到 %+v", c)
	}
	if c := sanitizeCard(map[string]any{"id": "only-id"}); c != nil {
		t.Fatalf("缺 name 应拒绝，得到 %+v", c)
	}
	if c := sanitizeCard(map[string]any{}); c != nil {
		t.Fatalf("空对象应拒绝，得到 %+v", c)
	}
}

// 回归：动态卡的所有数值字段必须有默认值且落在合法区间，枚举字段必须白名单。
func TestSanitizeCardDefaultsAndEnums(t *testing.T) {
	c := sanitizeCard(map[string]any{
		"id":   "dyn_1",
		"name": "动态角色",
		"persona": map[string]any{
			"traits":        []any{"a", "b", "c", "d", "e", "f", "g", "h"},
			"conflict_level": "nonsense",
		},
		"voice": map[string]any{
			"emotion_default": "furious",
		},
	})
	if c == nil {
		t.Fatal("合法动态卡不该被拒绝")
	}
	if len(c.Persona.Traits) != 6 {
		t.Fatalf("traits 应截到 6 条，实际 %d", len(c.Persona.Traits))
	}
	if c.Persona.ConflictLevel != "medium" {
		t.Fatalf("非法 conflict_level 应回退 medium，实际 %q", c.Persona.ConflictLevel)
	}
	if c.Voice.EmotionDefault != "neutral" {
		t.Fatalf("非法 emotion_default 应回退 neutral，实际 %q", c.Voice.EmotionDefault)
	}
	if c.Persona.CooperationLevel != 0.6 || c.Persona.LeadershipTendency != 0.5 {
		t.Fatalf("persona 数值默认值不符: %+v", c.Persona)
	}
	if c.Behavior.SpeakProbability != 0.7 || c.Behavior.InterruptProbability != 0.3 ||
		c.Behavior.AvgSpeakDuration != 30 || c.Behavior.SummaryTendency != 0.3 {
		t.Fatalf("behavior 数值默认值不符: %+v", c.Behavior)
	}
	if c.Voice.Provider != "stepfun" || c.Voice.Rate != 1 {
		t.Fatalf("voice 默认值不符: %+v", c.Voice)
	}
	if c.Avatar.PresetID == "" || len(c.Avatar.EmotionSet) == 0 {
		t.Fatalf("avatar 默认值不符: %+v", c.Avatar)
	}
}

// 回归：超长字段必须截断（防止客户端塞进 1MB 的 speaking_style）。
func TestSanitizeCardTruncates(t *testing.T) {
	c := sanitizeCard(map[string]any{
		"id":   strings.Repeat("i", 200),
		"name": strings.Repeat("名", 100),
		"persona": map[string]any{
			"speaking_style": strings.Repeat("风", 500),
		},
	})
	if c == nil {
		t.Fatal("应接受")
	}
	if len([]rune(c.ID)) != 64 {
		t.Fatalf("id 应截到 64 rune，实际 %d", len([]rune(c.ID)))
	}
	if len([]rune(c.Name)) != 32 {
		t.Fatalf("name 应截到 32 rune，实际 %d", len([]rune(c.Name)))
	}
	if len([]rune(c.Persona.SpeakingStyle)) != 200 {
		t.Fatalf("speaking_style 应截到 200 rune，实际 %d", len([]rune(c.Persona.SpeakingStyle)))
	}
}

// 回归：BuildReplyPayload 的默认值必须与 TS 一致（history 空数组而非 null，
// speakerKind 默认 candidate，panelDuty 只认 support/lead）。
func TestBuildReplyPayloadDefaults(t *testing.T) {
	card := &types.RoleCard{ID: "c1", Name: "候选人"}
	p := BuildReplyPayload(map[string]any{}, card)

	if p.History == nil {
		t.Fatal("history 必须是 []，不能是 nil")
	}
	if p.SpeakerKind != "candidate" {
		t.Fatalf("speakerKind 默认应为 candidate，实际 %q", p.SpeakerKind)
	}
	if p.Phase != "开局框架阶段" {
		t.Fatalf("phase 默认值不符: %q", p.Phase)
	}
	if p.PanelDuty != "" {
		t.Fatalf("未指定 panelDuty 时应为空，实际 %q", p.PanelDuty)
	}
	if p.CurrentKeyPoint != nil || p.PhaseRemainingMs != nil || p.SelfIntro != "" {
		t.Fatal("可选字段不该被填默认值")
	}

	// 非法 panelDuty 必须被忽略。
	p = BuildReplyPayload(map[string]any{"panelDuty": "nonsense"}, card)
	if p.PanelDuty != "" {
		t.Fatalf("非法 panelDuty 应被忽略，实际 %q", p.PanelDuty)
	}
	p = BuildReplyPayload(map[string]any{"panelDuty": "support", "speakerKind": "host"}, card)
	if p.PanelDuty != "support" || p.SpeakerKind != "host" {
		t.Fatalf("合法枚举未生效: %+v", p)
	}
}

// 回归：模型回 JSON 时取 content 字段；回纯文本时原样透传；空回复走兜底文案。
func TestParseReply(t *testing.T) {
	// 1. 标准 JSON
	got := parseReply(`{"content":"我认为应该先定框架","emotion":"positive","target":"user","stepfun_tts_instruction":"语速稍快"}`, "neutral")
	if got["content"] != "我认为应该先定框架" {
		t.Fatalf("JSON content 未提取: %v", got["content"])
	}
	if got["emotion"] != "positive" {
		t.Fatalf("emotion 未提取: %v", got["emotion"])
	}
	if got["target"] != "user" {
		t.Fatalf("target 未提取: %v", got["target"])
	}
	if got["stepfun_tts_instruction"] != "语速稍快" {
		t.Fatalf("tts instruction 未提取: %v", got["stepfun_tts_instruction"])
	}

	// 2. 纯文本（模型没按 JSON 回）
	got = parseReply("  我觉得这个方案可行  ", "tense")
	if got["content"] != "我觉得这个方案可行" {
		t.Fatalf("纯文本未透传: %v", got["content"])
	}
	if got["emotion"] != "tense" {
		t.Fatalf("纯文本应回退到卡片默认情绪，实际 %v", got["emotion"])
	}
	if got["target"] != nil || got["stepfun_tts_instruction"] != nil {
		t.Fatalf("纯文本不该有 target/instruction: %v", got)
	}

	// 3. 空回复
	got = parseReply("   ", "neutral")
	if got["content"] != EmptyReplyFallback {
		t.Fatalf("空回复应走兜底文案，实际 %v", got["content"])
	}

	// 4. JSON 但 content 为空 → 保留原文
	got = parseReply(`{"emotion":"serious"}`, "neutral")
	if got["content"] == "" {
		t.Fatal("content 为空时不该丢原文")
	}
	if got["emotion"] != "serious" {
		t.Fatalf("emotion 应生效，实际 %v", got["emotion"])
	}
}

// 回归：用户发言占比按条数算，四舍五入到整数百分比。
func TestVoiceShareOf(t *testing.T) {
	if got := VoiceShareOf(nil); got != 0 {
		t.Fatalf("空历史应为 0，实际 %d", got)
	}
	h := []types.HistoryItem{
		{SenderID: "user"}, {SenderID: "ai"}, {SenderID: "user"}, {SenderID: "ai"},
	}
	if got := VoiceShareOf(h); got != 50 {
		t.Fatalf("2/4 应为 50，实际 %d", got)
	}
	h = []types.HistoryItem{{SenderID: "user"}, {SenderID: "ai"}, {SenderID: "ai"}}
	if got := VoiceShareOf(h); got != 33 {
		t.Fatalf("1/3 应四舍五入为 33，实际 %d", got)
	}
	h = []types.HistoryItem{{SenderID: "user"}, {SenderID: "ai"}}
	if got := VoiceShareOf(h); got != 50 {
		t.Fatalf("1/2 应为 50，实际 %d", got)
	}
}

// 回归：ReadPayload 只接受对象，其它类型回 nil（handler 据此回 400）。
func TestReadPayload(t *testing.T) {
	if m := ReadPayload(map[string]any{"a": 1}); m == nil || m["a"] != 1 {
		t.Fatalf("对象应通过: %v", m)
	}
	for _, bad := range []any{nil, "str", 42, []any{1, 2}} {
		if m := ReadPayload(bad); m != nil {
			t.Fatalf("%T 应被拒绝，得到 %v", bad, m)
		}
	}
}
