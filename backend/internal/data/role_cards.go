// Package data 提供与前端共享的角色、形象和 LLM 厂商数据。
package data

import (
	"strings"

	"interview/backend/internal/types"
)

// StepfunVoiceIDs 将角色卡音色编号映射到官方音色 ID。
var StepfunVoiceIDs = map[string]string{
	"voice_01": "zhengpaiqingnian",
	"voice_02": "shenchennanyin",
	"voice_03": "shuangkuainansheng",
	"voice_04": "ganliannvsheng",
	"voice_05": "zhixingjiejie",
}

// RoleCards 是首发 12 张角色卡，与 src/data/roleCards.ts 顺序一致。
var RoleCards = []types.RoleCard{
	{
		ID:       "tech_visionary",
		Name:     "科技远见者",
		Industry: "tech",
		Persona: types.RolePersona{
			Traits:             []string{"激进", "第一性原理", "爱挑战"},
			SpeakingStyle:      "fast, assertive, data-driven",
			ConflictStrategy:   "challenge_others",
			CooperationLevel:   0.4,
			LeadershipTendency: 0.8,
			ConflictLevel:      "high",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_01"],
			Rate:           1.15,
			EmotionDefault: "neutral",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "visionary_01",
			EmotionSet: []string{"neutral", "positive", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.85,
			InterruptProbability: 0.6,
			AvgSpeakDuration:     25,
			ResponseToChallenge:  "counter_attack",
			SummaryTendency:      0.3,
		},
	},
	{
		ID:       "product_legend",
		Name:     "产品传奇",
		Industry: "tech",
		Persona: types.RolePersona{
			Traits:             []string{"极简", "挑剔", "完美主义"},
			SpeakingStyle:      "precise, critical, depth-seeking",
			ConflictStrategy:   "question_frequently",
			CooperationLevel:   0.5,
			LeadershipTendency: 0.6,
			ConflictLevel:      "medium",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_02"],
			Rate:           0.95,
			EmotionDefault: "neutral",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "legend_01",
			EmotionSet: []string{"neutral", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.7,
			InterruptProbability: 0.35,
			AvgSpeakDuration:     30,
			ResponseToChallenge:  "defend_with_depth",
			SummaryTendency:      0.4,
		},
	},
	{
		ID:       "supply_chain_master",
		Name:     "供应链大师",
		Industry: "tech",
		Persona: types.RolePersona{
			Traits:             []string{"稳健", "数据驱动"},
			SpeakingStyle:      "steady, data-driven, coordinating",
			ConflictStrategy:   "supplement_data",
			CooperationLevel:   0.7,
			LeadershipTendency: 0.5,
			ConflictLevel:      "low",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_03"],
			Rate:           1,
			EmotionDefault: "neutral",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "master_01",
			EmotionSet: []string{"neutral", "positive"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.65,
			InterruptProbability: 0.2,
			AvgSpeakDuration:     25,
			ResponseToChallenge:  "reconcile",
			SummaryTendency:      0.5,
		},
	},
	{
		ID:       "crypto_pioneer",
		Name:     "加密先锋",
		Industry: "tech",
		Persona: types.RolePersona{
			Traits:             []string{"高调", "营销导向"},
			SpeakingStyle:      "loud, hype-driven, attention-seeking",
			ConflictStrategy:   "create_topics",
			CooperationLevel:   0.35,
			LeadershipTendency: 0.7,
			ConflictLevel:      "high",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_01"],
			Rate:           1.2,
			EmotionDefault: "positive",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "pioneer_01",
			EmotionSet: []string{"neutral", "positive"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.8,
			InterruptProbability: 0.55,
			AvgSpeakDuration:     20,
			ResponseToChallenge:  "counter_attack",
			SummaryTendency:      0.2,
		},
	},
	{
		ID:       "value_investor",
		Name:     "价值投资者",
		Industry: "finance",
		Persona: types.RolePersona{
			Traits:             []string{"长期主义", "保守"},
			SpeakingStyle:      "slow, conservative, summarizing",
			ConflictStrategy:   "slow_speech_summary",
			CooperationLevel:   0.5,
			LeadershipTendency: 0.6,
			ConflictLevel:      "low",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_02"],
			Rate:           0.8,
			EmotionDefault: "serious",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "investor_01",
			EmotionSet: []string{"neutral", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.6,
			InterruptProbability: 0.15,
			AvgSpeakDuration:     30,
			ResponseToChallenge:  "patient_rebuttal",
			SummaryTendency:      0.6,
		},
	},
	{
		ID:       "ib_analyst",
		Name:     "投行分析师",
		Industry: "finance",
		Persona: types.RolePersona{
			Traits:             []string{"高压", "结果导向"},
			SpeakingStyle:      "fast, result-driven, number-heavy",
			ConflictStrategy:   "fast_rebuttal",
			CooperationLevel:   0.3,
			LeadershipTendency: 0.7,
			ConflictLevel:      "high",
			LegacyID:           "char1",
			LegacyName:         "张强",
			LegacyPersonality:  "强势控场型：开局倾向于抢占话语权。但在深入讨论环节，他会收敛锋芒，转而提出极具竞争力的战略观点，用数据或逻辑强力推动方案进展。",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_04"],
			Rate:           1.25,
			EmotionDefault: "tense",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "analyst_01",
			EmotionSet: []string{"neutral", "tense", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.85,
			InterruptProbability: 0.65,
			AvgSpeakDuration:     22,
			ResponseToChallenge:  "counter_attack",
			SummaryTendency:      0.25,
		},
	},
	{
		ID:       "strategy_consultant",
		Name:     "战略顾问",
		Industry: "consulting",
		Persona: types.RolePersona{
			Traits:             []string{"结构化", "MECE"},
			SpeakingStyle:      "structured, framework-driven, guiding",
			ConflictStrategy:   "framework_speech",
			CooperationLevel:   0.75,
			LeadershipTendency: 0.8,
			ConflictLevel:      "low",
			LegacyID:           "char2",
			LegacyName:         "李雅",
			LegacyPersonality:  "逻辑枢纽型：擅长归纳提炼。在深入讨论时，她会从多维度补全方案，确保讨论不偏离核心指标。后期她会敏锐观察讨论进度，适时引导团队进入总结环节。",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_05"],
			Rate:           1,
			EmotionDefault: "neutral",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "consultant_01",
			EmotionSet: []string{"neutral", "positive", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.75,
			InterruptProbability: 0.25,
			AvgSpeakDuration:     28,
			ResponseToChallenge:  "reframe",
			SummaryTendency:      0.7,
		},
	},
	{
		ID:       "brand_director",
		Name:     "品牌总监",
		Industry: "fmcg",
		Persona: types.RolePersona{
			Traits:             []string{"创意", "感性"},
			SpeakingStyle:      "emotional, storytelling, inspiring",
			ConflictStrategy:   "storytelling",
			CooperationLevel:   0.65,
			LeadershipTendency: 0.5,
			ConflictLevel:      "low",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_04"],
			Rate:           1,
			EmotionDefault: "positive",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "brand_01",
			EmotionSet: []string{"neutral", "positive"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.7,
			InterruptProbability: 0.3,
			AvgSpeakDuration:     25,
			ResponseToChallenge:  "emotional_appeal",
			SummaryTendency:      0.35,
		},
	},
	{
		ID:       "ops_director",
		Name:     "运营总监",
		Industry: "manufacturing",
		Persona: types.RolePersona{
			Traits:             []string{"务实", "流程导向"},
			SpeakingStyle:      "pragmatic, process-oriented, cost-aware",
			ConflictStrategy:   "focus_cost_efficiency",
			CooperationLevel:   0.6,
			LeadershipTendency: 0.4,
			ConflictLevel:      "low",
			LegacyID:           "char3",
			LegacyName:         "王敏",
			LegacyPersonality:  "务实执行型：关注可落地性。在深入讨论阶段，她会提出各种实际场景下的挑战，并给出可行的解决方案，为整体框架注入具体的血肉。",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_03"],
			Rate:           1,
			EmotionDefault: "neutral",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "ops_01",
			EmotionSet: []string{"neutral", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.65,
			InterruptProbability: 0.2,
			AvgSpeakDuration:     25,
			ResponseToChallenge:  "practical_fix",
			SummaryTendency:      0.45,
		},
	},
	{
		ID:       "industry_expert",
		Name:     "行业专家",
		Industry: "medical_education",
		Persona: types.RolePersona{
			Traits:             []string{"严谨", "耐心"},
			SpeakingStyle:      "rigorous, patient, corrective",
			ConflictStrategy:   "supplement_background",
			CooperationLevel:   0.6,
			LeadershipTendency: 0.5,
			ConflictLevel:      "low",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_05"],
			Rate:           0.9,
			EmotionDefault: "neutral",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "expert_01",
			EmotionSet: []string{"neutral", "serious"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.6,
			InterruptProbability: 0.2,
			AvgSpeakDuration:     30,
			ResponseToChallenge:  "correct_errors",
			SummaryTendency:      0.4,
		},
	},
	{
		ID:       "hr_manager",
		Name:     "招聘经理",
		Industry: "hr",
		Persona: types.RolePersona{
			Traits:             []string{"亲和", "行为面试"},
			SpeakingStyle:      "warm, coordinating, consensus-building",
			ConflictStrategy:   "coordinate_summarize",
			CooperationLevel:   0.8,
			LeadershipTendency: 0.6,
			ConflictLevel:      "low",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_04"],
			Rate:           1,
			EmotionDefault: "positive",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "hr_01",
			EmotionSet: []string{"neutral", "positive"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.7,
			InterruptProbability: 0.15,
			AvgSpeakDuration:     25,
			ResponseToChallenge:  "mediate",
			SummaryTendency:      0.6,
		},
	},
	{
		ID:       "tech_interviewer",
		Name:     "技术面试官",
		Industry: "internet",
		Persona: types.RolePersona{
			Traits:             []string{"逻辑", "深度"},
			SpeakingStyle:      "logical, deep-diving, stress-testing",
			ConflictStrategy:   "probe_details",
			CooperationLevel:   0.4,
			LeadershipTendency: 0.6,
			ConflictLevel:      "medium",
		},
		Voice: types.RoleVoice{
			Provider:       "stepfun",
			VoiceID:        StepfunVoiceIDs["voice_02"],
			Rate:           1.05,
			EmotionDefault: "serious",
		},
		Avatar: types.RoleAvatar{
			PresetID:   "tech_01",
			EmotionSet: []string{"neutral", "serious", "tense"},
		},
		Behavior: types.RoleBehavior{
			SpeakProbability:     0.8,
			InterruptProbability: 0.5,
			AvgSpeakDuration:     25,
			ResponseToChallenge:  "counter_attack",
			SummaryTendency:      0.3,
		},
	},
}

// IndustryKeywords 是岗位到行业的关键词映射。
var IndustryKeywords = map[string][]string{
	"tech":              {"技术", "开发", "算法", "工程师", "前端", "后端", "数据", "测试", "运维", "架构"},
	"finance":           {"金融", "投资", "银行", "证券", "基金", "风控", "财务", "审计", "会计"},
	"consulting":        {"咨询", "战略", "商分", "商业分析"},
	"fmcg":              {"快消", "市场", "品牌", "营销", "销售", "运营", "广告"},
	"manufacturing":     {"制造", "供应链", "生产", "物流", "采购", "工业"},
	"medical_education": {"医疗", "教育", "医药", "医生", "教师", "培训"},
	"hr":                {"hr", "人力", "招聘", "行政", "职能"},
	"internet":          {"互联网", "产品", "运营", "增长"},
}

// 多行业命中时，按 TS 对象的键顺序取第一个（例如「运营」）。
var industryOrder = [...]string{"tech", "finance", "consulting", "fmcg", "manufacturing", "medical_education", "hr", "internet"}

// InferIndustry 根据岗位名称推断行业，未命中时回落到 internet。
func InferIndustry(jobTitle string) string {
	jt := strings.ToLower(jobTitle)
	for _, industry := range industryOrder {
		for _, keyword := range IndustryKeywords[industry] {
			if strings.Contains(jt, strings.ToLower(keyword)) {
				return industry
			}
		}
	}
	return "internet"
}

// CardDisplayRole 返回与原 AGGRESSIVE / STRUCTURED / DETAIL 兼容的展示角色。
func CardDisplayRole(card types.RoleCard) string {
	if card.Persona.ConflictLevel == "high" {
		return "AGGRESSIVE"
	}
	if card.Persona.CooperationLevel >= 0.7 || card.Persona.LeadershipTendency >= 0.75 {
		return "STRUCTURED"
	}
	return "DETAIL"
}

// FindRoleCard 按 ID 查找候选人角色卡；未找到时返回 nil。
func FindRoleCard(id string) *types.RoleCard {
	for i := range RoleCards {
		if RoleCards[i].ID == id {
			return &RoleCards[i]
		}
	}
	return nil
}
