package data

import "interview/backend/internal/types"

// AvatarPresets 与 src/data/avatars.ts 一致，包含候选人和主持形象。
var AvatarPresets = []types.AvatarPreset{
	{
		ID:              "visionary_01",
		Name:            "远见者",
		Industry:        "tech",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/notionists/svg?seed=Visionary&backgroundColor=b6e3f4",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_01",
		Tags:            []string{"科技", "激进", "远见"},
	},
	{
		ID:              "legend_01",
		Name:            "传奇产品人",
		Industry:        "tech",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/notionists/svg?seed=Legend&backgroundColor=c0aede",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_02",
		Tags:            []string{"科技", "挑剔", "深度"},
	},
	{
		ID:              "master_01",
		Name:            "供应链大师",
		Industry:        "tech",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/avataaars/svg?seed=Master&backgroundColor=d1d4f9",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_03",
		Tags:            []string{"科技", "稳健", "数据"},
	},
	{
		ID:              "pioneer_01",
		Name:            "加密先锋",
		Industry:        "tech",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/big-smile/svg?seed=Pioneer&backgroundColor=ffdfbf",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_01",
		Tags:            []string{"科技", "高调", "营销"},
	},
	{
		ID:              "investor_01",
		Name:            "价值投资者",
		Industry:        "finance",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/personas/svg?seed=Investor&backgroundColor=b6e3f4",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_02",
		Tags:            []string{"金融", "保守", "长期"},
	},
	{
		ID:              "analyst_01",
		Name:            "投行分析师",
		Industry:        "finance",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/personas/svg?seed=Analyst&backgroundColor=ffd5dc",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_04",
		Tags:            []string{"金融", "高压", "数字"},
	},
	{
		ID:              "consultant_01",
		Name:            "战略顾问",
		Industry:        "consulting",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/notionists/svg?seed=Consultant&backgroundColor=c0aede",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_05",
		Tags:            []string{"咨询", "结构化", "框架"},
	},
	{
		ID:              "brand_01",
		Name:            "品牌总监",
		Industry:        "fmcg",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/big-smile/svg?seed=Brand&backgroundColor=ffdfbf",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_04",
		Tags:            []string{"快消", "创意", "故事"},
	},
	{
		ID:              "ops_01",
		Name:            "运营总监",
		Industry:        "manufacturing",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/avataaars/svg?seed=Ops&backgroundColor=d1d4f9",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_03",
		Tags:            []string{"制造", "务实", "流程"},
	},
	{
		ID:              "expert_01",
		Name:            "行业专家",
		Industry:        "medical_education",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/personas/svg?seed=Expert&backgroundColor=b6e3f4",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_05",
		Tags:            []string{"医疗", "教育", "严谨"},
	},
	{
		ID:              "hr_01",
		Name:            "招聘经理",
		Industry:        "hr",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/big-smile/svg?seed=HR&backgroundColor=ffd5dc",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_04",
		Tags:            []string{"HR", "亲和", "协调"},
	},
	{
		ID:              "tech_01",
		Name:            "技术面试官",
		Industry:        "internet",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/notionists/svg?seed=Tech&backgroundColor=c0aede",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "stepfun_voice_02",
		Tags:            []string{"互联网", "逻辑", "追问"},
	},
	{
		ID:              "host_01",
		Name:            "主持面试官",
		Industry:        "general",
		Type:            "preset",
		AssetURL:        "https://api.dicebear.com/7.x/notionists/svg?seed=Host&backgroundColor=d1d4f9",
		VisemeAssetURL:  nil,
		EmotionAssetURL: nil,
		DefaultVoiceID:  "linjiajiejie",
		Tags:            []string{"主持", "控场", "流程"},
	},
}

// FindAvatarPreset 按 ID 查找预设形象，未找到时返回 nil。
func FindAvatarPreset(id string) *types.AvatarPreset {
	for i := range AvatarPresets {
		if AvatarPresets[i].ID == id {
			return &AvatarPresets[i]
		}
	}
	return nil
}

// AvatarIndustryCount 返回预设形象覆盖的行业数。
func AvatarIndustryCount() int {
	industries := make(map[string]struct{}, len(AvatarPresets))
	for _, preset := range AvatarPresets {
		industries[preset.Industry] = struct{}{}
	}
	return len(industries)
}
