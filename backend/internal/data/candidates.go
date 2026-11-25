package data

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"interview/backend/internal/types"
)

var candidateNames = []string{
	"林清", "周野", "苏芮", "陈嘉禾", "许知远", "沈亦舟",
	"顾南", "唐棠", "白露", "程野", "叶青", "罗一鸣",
}

var candidateMajors = []string{
	"工商管理", "经济学", "计算机科学与技术", "统计学", "市场营销",
	"工业工程", "金融学", "心理学", "新闻传播学", "信息管理与信息系统",
	"物流管理", "社会学",
}

var candidateSchools = []string{
	"985 院校", "211 院校", "双一流院校", "海外 QS 前 100", "财经类强校", "理工类强校",
}

var educationCombos = [...][3]string{
	{"本科", "硕士", "本科"},
	{"硕士", "本科", "博士"},
	{"本科", "硕士", "硕士"},
	{"硕士", "博士", "本科"},
	{"本科", "博士", "硕士"},
}

// 主持面试官不参与候选人音色或形象的随机分配。
var candidateVoices = []string{
	StepfunVoiceIDs["voice_01"],
	StepfunVoiceIDs["voice_02"],
	StepfunVoiceIDs["voice_03"],
	StepfunVoiceIDs["voice_04"],
}

var candidateAvatars = []string{"consultant_01", "brand_01", "ops_01", "expert_01", "hr_01"}

// candidateRNG 保留 TS 的 Park–Miller 序列，以便按 seed 复现同一批候选人。
func candidateRNG(seed float64) func() float64 {
	s := math.Mod(math.Abs(math.Floor(seed)), 2147483647)
	if s == 0 {
		s = 1
	}
	return func() float64 {
		s = math.Mod(s*16807, 2147483647)
		return (s - 1) / 2147483646
	}
}

func pickDistinct(pool []string, count int, random func() float64) []string {
	remaining := slices.Clone(pool)
	out := make([]string, 0, min(count, len(remaining)))
	for len(out) < count && len(remaining) > 0 {
		i := int(math.Floor(random()*float64(len(remaining)))) % len(remaining)
		out = append(out, remaining[i])
		remaining = slices.Delete(remaining, i, i+1)
	}
	return out
}

// GenerateCandidatesInput 的 Seed 是可选的有限 JS number；nil 使用当前毫秒时间戳。
type GenerateCandidatesInput struct {
	Company  string   `json:"company"`
	JobTitle string   `json:"jobTitle"`
	Seed     *float64 `json:"seed,omitempty"`
}

// GenerateCandidates 按公司和岗位生成 3 位可复现的 AI 候选人。
func GenerateCandidates(input GenerateCandidatesInput) []types.RoleCard {
	seed := float64(time.Now().UnixMilli())
	if input.Seed != nil {
		seed = *input.Seed
	}
	// JSON 对有限浮点数的格式化与 JS 数字转字符串一致；+0 消除负零。
	seedID, err := json.Marshal(math.Mod(seed, 100000) + 0)
	if err != nil {
		panic("GenerateCandidates: seed must be finite")
	}
	random := candidateRNG(seed)
	company, jobTitle := input.Company, input.JobTitle
	if company == "" {
		company = "目标公司"
	}
	if jobTitle == "" {
		jobTitle = "目标岗位"
	}

	names := pickDistinct(candidateNames, 3, random)
	majors := pickDistinct(candidateMajors, 3, random)
	schools := pickDistinct(candidateSchools, 3, random)
	voices := pickDistinct(candidateVoices, 3, random)
	avatars := pickDistinct(candidateAvatars, 3, random)
	combo := educationCombos[int(math.Floor(random()*float64(len(educationCombos))))%len(educationCombos)]

	internships := [...]string{
		company + " " + jobTitle + " 实习 6 个月",
		company + " 暑期 " + jobTitle + " 实习",
		company + " " + jobTitle + " 实习生（转正评估 A）",
	}
	personas := [...]types.RolePersona{
		{
			Traits:             []string{"结构化", "爱搭框架", "推动流程"},
			SpeakingStyle:      "先给结论再给依据，语速中等",
			ConflictStrategy:   "reframe",
			CooperationLevel:   0.75,
			LeadershipTendency: 0.8,
			ConflictLevel:      "low",
		},
		{
			Traits:             []string{"质疑型", "数据敏感", "爱追问"},
			SpeakingStyle:      "短句、反问多，喜欢用数字压人",
			ConflictStrategy:   "challenge_others",
			CooperationLevel:   0.4,
			LeadershipTendency: 0.6,
			ConflictLevel:      "high",
		},
		{
			Traits:             []string{"务实", "细节控", "善收尾"},
			SpeakingStyle:      "具体、举例多，擅长把方案落到执行",
			ConflictStrategy:   "compromise",
			CooperationLevel:   0.7,
			LeadershipTendency: 0.45,
			ConflictLevel:      "medium",
		},
	}

	cards := make([]types.RoleCard, 0, len(names))
	industry := InferIndustry(jobTitle)
	for i, name := range names {
		cards = append(cards, types.RoleCard{
			ID:       fmt.Sprintf("candidate_%d_%s", i+1, seedID),
			Name:     name,
			Industry: industry,
			Persona:  personas[i],
			Voice: types.RoleVoice{
				Provider:       "stepfun",
				VoiceID:        voices[i],
				Rate:           [...]float64{1.0, 1.08, 0.96}[i],
				EmotionDefault: "neutral",
			},
			Avatar: types.RoleAvatar{
				PresetID:   avatars[i],
				EmotionSet: []string{"neutral", "positive", "serious"},
			},
			Behavior: types.RoleBehavior{
				SpeakProbability:     [...]float64{0.8, 0.7, 0.6}[i],
				InterruptProbability: [...]float64{0.35, 0.5, 0.25}[i],
				AvgSpeakDuration:     [...]float64{35, 28, 40}[i],
				ResponseToChallenge:  [...]string{"reframe", "counter_attack", "concede_and_extend"}[i],
				SummaryTendency:      [...]float64{0.5, 0.25, 0.35}[i],
			},
			Background: &types.CandidateBackground{
				Education:  combo[i],
				School:     schools[i],
				Major:      majors[i],
				Internship: internships[i],
			},
		})
	}
	return cards
}
