package types

import (
	"encoding/json"
	"sort"
	"testing"
)

// 回归：这些 JSON 键名就是前端契约本身。改一个字段名 = 前端静默拿到 undefined，
// 所以这里逐字锁定，不靠「看起来对」。
func TestJSONKeyContract(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  []string
	}{
		{
			name:  "RoleCard",
			value: RoleCard{},
			want: []string{
				"avatar", "behavior", "id", "industry", "name", "persona", "voice",
			},
		},
		{
			name:  "RolePersona",
			value: RolePersona{},
			want: []string{
				"conflict_level", "conflict_strategy", "cooperation_level",
				"leadership_tendency", "speaking_style", "traits",
			},
		},
		{
			name:  "RoleVoice",
			value: RoleVoice{},
			want:  []string{"emotion_default", "provider", "rate", "voice_id"},
		},
		{
			name:  "RoleBehavior",
			value: RoleBehavior{},
			want: []string{
				"avg_speak_duration", "interrupt_probability", "response_to_challenge",
				"speak_probability", "summary_tendency",
			},
		},
		{
			name:  "Message",
			value: Message{},
			want: []string{
				"content", "id", "senderId", "senderName", "timestamp", "type",
			},
		},
		{
			name:  "GameEvent",
			value: GameEvent{},
			want:  []string{"actor", "event_type", "target", "timestamp_ms"},
		},
		{
			name:  "VisualFeatureRow",
			value: VisualFeatureRow{},
			want:  []string{"emotion", "engagement", "eye_contact", "head_pose", "timestamp_ms"},
		},
		{
			name:  "InterviewReport",
			value: InterviewReport{},
			want: []string{
				"band", "band_advice", "core_focus", "dimensions", "format",
				"overall_score", "session_id", "suggestions", "weights",
			},
		},
		{
			name:  "DimensionResult",
			value: DimensionResult{},
			want:  []string{"evidence", "max", "score"},
		},
		{
			name:  "HistoryItem",
			value: HistoryItem{},
			want:  []string{"content", "senderId", "senderName"},
		},
		{
			name:  "ReplyPayload",
			value: ReplyPayload{},
			want:  []string{"card", "history", "jobTitle", "phase", "topic"},
		},
		{
			name:  "AvatarPreset",
			value: AvatarPreset{},
			want: []string{
				"asset_url", "default_voice_id", "emotion_asset_url", "id",
				"industry", "name", "tags", "type", "viseme_asset_url",
			},
		},
		{
			name:  "InterviewerCard",
			value: InterviewerCard{},
			want: []string{
				"archetype", "avatar", "bio", "company", "id", "jobFamilies",
				"level", "name", "role", "title", "voiceId", "yearsExperience",
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, err := json.Marshal(c.value)
			if err != nil {
				t.Fatalf("序列化失败: %v", err)
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatalf("反序列化失败: %v", err)
			}
			got := make([]string, 0, len(m))
			for k := range m {
				got = append(got, k)
			}
			sort.Strings(got)
			want := append([]string(nil), c.want...)
			sort.Strings(want)

			if len(got) != len(want) {
				t.Fatalf("键集合不符\n got: %v\nwant: %v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("键集合不符\n got: %v\nwant: %v", got, want)
				}
			}
		})
	}
}

// 回归：omitempty 字段在零值时必须消失（前端用 `in` / undefined 判定可选字段）。
func TestOmitEmptyFields(t *testing.T) {
	raw, err := json.Marshal(Message{})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"startMs", "endMs", "confidence", "stepfunSegmentId", "emotion", "speaker", "source"} {
		if _, present := m[k]; present {
			t.Fatalf("零值字段 %q 应被 omitempty 省略，实际出现: %v", k, m)
		}
	}

	// 非零值必须出现。
	start := 1.5
	raw, err = json.Marshal(Message{StartMs: &start})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["startMs"] != 1.5 {
		t.Fatalf("非零 startMs 应出现，实际 %v", m)
	}
}

// 回归：RoleCard 的 background 是可选指针，nil 时不能出现（前端据此判断是否渲染学历块）。
func TestRoleCardBackgroundOptional(t *testing.T) {
	raw, _ := json.Marshal(RoleCard{})
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if _, present := m["background"]; present {
		t.Fatal("background 为 nil 时不该出现")
	}

	raw, _ = json.Marshal(RoleCard{Background: &CandidateBackground{School: "某大学"}})
	m = nil
	_ = json.Unmarshal(raw, &m)
	bg, ok := m["background"].(map[string]any)
	if !ok {
		t.Fatalf("background 应为对象，实际 %T", m["background"])
	}
	if bg["school"] != "某大学" {
		t.Fatalf("background 内容不符: %v", bg)
	}
}

// 回归：InterviewReport 的 dimensions 是 map，空 map 必须序列化成 {} 而不是 null
// （前端 Object.entries 对 null 会抛）。
func TestInterviewReportDimensionsShape(t *testing.T) {
	raw, err := json.Marshal(InterviewReport{
		Dimensions: map[string]DimensionResult{},
		Weights:    map[string]float64{},
		Suggestions: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["dimensions"].(map[string]any); !ok {
		t.Fatalf("dimensions 应为对象，实际 %T: %v", m["dimensions"], m["dimensions"])
	}
	if _, ok := m["weights"].(map[string]any); !ok {
		t.Fatalf("weights 应为对象，实际 %T: %v", m["weights"], m["weights"])
	}
	if _, ok := m["suggestions"].([]any); !ok {
		t.Fatalf("suggestions 应为数组，实际 %T: %v", m["suggestions"], m["suggestions"])
	}
}
