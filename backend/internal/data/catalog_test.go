package data

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"interview/backend/internal/types"
)

// 对照原 TS 值：递归排序对象键，保留数组顺序，对 JSON.stringify 的 UTF-8 结果取 SHA-256。
// 这样可同时验证所有字符串、数值、字段名，以及缺省字段与 null / [] 的区别。
func assertTSJSON(t *testing.T, got any, wantHash string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var object any
	if err := decoder.Decode(&object); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(object); err != nil {
		t.Fatal(err)
	}
	canonical := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if gotHash := fmt.Sprintf("%x", sha256.Sum256(canonical)); gotHash != wantHash {
		t.Fatalf("TS snapshot mismatch: got %s, want %s\nJSON: %s", gotHash, wantHash, raw)
	}
}

func TestCatalogMatchesTS(t *testing.T) {
	for _, tt := range []struct {
		name string
		got  any
		hash string
	}{
		{"roles", RoleCards, "68559f90bf3535f5918a6a2eebf3ebaeb11ae37cba6213925d68dd2709d80350"},
		{"host", HostCard, "8affea67ffe23c63b1844be0eb3d9a752351d1e255da82349c16cee3761c8756"},
		{"avatars", AvatarPresets, "30571eb9667a23e65249312ad79db0edbdb4ab4c3f6ded77fa447e49eb201ae4"},
		{"providers", LlmProviders, "2ef913fce52d718ea3270be6308c70e4cd42b87defb069dbd3eb2410b2dc2594"},
		{"user", UserInfo, "1b7210a5a36c4102ba71da87e8e6597c8a9a7a2d2631f7af781846f4136b1d8f"},
		{"voices", StepfunVoiceIDs, "6b7ec76f2b0fec7ef192c2a9c97476731e6f292f238e1cc2b81ac88d0c1ca3f5"},
		{"industries", IndustryKeywords, "1406695ab265e9fd1bb42e16957bdf8e324018081b1ce50582502d1cb9c6a9e3"},
	} {
		t.Run(tt.name, func(t *testing.T) { assertTSJSON(t, tt.got, tt.hash) })
	}
}

func TestAvatarCoverage(t *testing.T) {
	// PRD 4.1.8: 12 张候选人卡，至少 8 个预设、覆盖至少 4 行业；当前精确计数如下。
	if len(RoleCards) != 12 || len(AvatarPresets) != 13 || AvatarIndustryCount() != 9 {
		t.Fatalf("unexpected catalog counts: roles=%d avatars=%d industries=%d", len(RoleCards), len(AvatarPresets), AvatarIndustryCount())
	}
	if HostCard.ID != HostCardID || HostCard.Avatar.PresetID != "host_01" {
		t.Fatalf("incorrect host binding: %+v", HostCard)
	}
	if FindRoleCard(HostCardID) != nil || FindRoleCard("nope_01") != nil || FindAvatarPreset("nope_01") != nil {
		t.Fatal("host or unknown IDs should not resolve from the role catalog; unknown avatars should not resolve")
	}
	for i := range RoleCards {
		if FindRoleCard(RoleCards[i].ID) != &RoleCards[i] {
			t.Fatalf("lookup failed for role %q", RoleCards[i].ID)
		}
	}
	seen := map[string]bool{}
	realNames := regexp.MustCompile(`马斯克|乔布斯|马云|马化腾|雷军|爱因斯坦`)
	for _, card := range append(slices.Clone(RoleCards), HostCard) {
		id := card.Avatar.PresetID
		if seen[id] {
			t.Errorf("avatar %q is shared by multiple role cards", id)
		}
		seen[id] = true
		preset := FindAvatarPreset(id)
		if preset == nil {
			t.Errorf("role %q has no preset %q", card.ID, id)
			continue
		}
		asset, err := url.Parse(preset.AssetURL)
		if err != nil || asset.Scheme != "https" || asset.Hostname() != "api.dicebear.com" {
			t.Errorf("non-DiceBear asset for %q: %s", id, preset.AssetURL)
		}
		if realNames.MatchString(card.Name) || realNames.MatchString(card.Persona.LegacyName) {
			t.Errorf("card %q uses a real person's name", card.ID)
		}
	}
}

func TestIsHostCard(t *testing.T) {
	for _, tt := range []struct {
		id   string
		want bool
	}{
		{"interviewer_host", true},
		{"host_01", false},
		{"hr_manager", false},
		{"INTERVIEWER_HOST", false},
		{"", false},
	} {
		t.Run(tt.id, func(t *testing.T) {
			if got := IsHostCard(tt.id); got != tt.want {
				t.Fatalf("IsHostCard(%q) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestInferIndustry(t *testing.T) {
	for _, tt := range []struct{ title, want string }{
		{"产品经理", "internet"},
		{"Java开发工程师", "tech"},
		{"投资经理", "finance"},
		{"HRBP", "hr"},
		{"战略咨询顾问", "consulting"},
		{"运营增长", "fmcg"},
		{"供应链经理", "manufacturing"},
		{"医疗培训", "medical_education"},
		{"金融数据分析", "tech"},
		{"未知岗位", "internet"},
		{"", "internet"},
	} {
		t.Run(tt.title, func(t *testing.T) {
			if got := InferIndustry(tt.title); got != tt.want {
				t.Fatalf("InferIndustry(%q) = %q, want %q", tt.title, got, tt.want)
			}
		})
	}
}

func TestCardDisplayRole(t *testing.T) {
	for _, tt := range []struct {
		name       string
		conflict   string
		coop, lead float64
		want       string
	}{
		{"high conflict wins", "high", 0.9, 0.9, "AGGRESSIVE"},
		{"cooperation boundary", "low", 0.7, 0.5, "STRUCTURED"},
		{"leadership boundary", "medium", 0.6, 0.75, "STRUCTURED"},
		{"below both", "low", 0.6999, 0.7499, "DETAIL"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			card := types.RoleCard{Persona: types.RolePersona{ConflictLevel: tt.conflict, CooperationLevel: tt.coop, LeadershipTendency: tt.lead}}
			if got := CardDisplayRole(card); got != tt.want {
				t.Fatalf("CardDisplayRole() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGenerateCandidates(t *testing.T) {
	for _, tt := range []struct {
		name, company, title string
		seed                 float64
		hash                 string
	}{
		{"source example", "字节跳动", "产品经理", 1, "0d4533fb62ddcbb99852b2276324bd90304f58d0460a4efad85f1934a2be109b"},
		{"new batch", "字节跳动", "产品经理", 2, "583d4817ee8d8c6612d5735d7b10c9aa922046e7c7a48eb7c2d73697006f8038"},
		{"default text and zero seed", "", "", 0, "f4af4f5478d349d32b4acd1d3bbcfd1f86b0cd080b5bc0ced995b2eae9abc795"},
		{"job match", "", "Java开发工程师", 42, "c0e5f4b901d1e91d95f5d73cf95bc679e10e0489d2939d4ebafd7db539a40e45"},
		{"negative fractional seed", "目标公司", "", -1.25, "a796ea8bf3612652da7a610c687ca499b1d744c8d219f5e3a991d73fd8addb9d"},
		{"scientific notation ID", "", "", 1e-8, "90438672690c6fffb138dd7e4a8e2e4f2a521a6d5f57462fff4d92934d8379ad"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := GenerateCandidatesInput{Company: tt.company, JobTitle: tt.title, Seed: &tt.seed}
			cards := GenerateCandidates(input)
			if len(cards) != 3 {
				t.Fatalf("got %d candidates, want 3", len(cards))
			}
			for _, card := range cards {
				if strings.TrimSpace(card.Name) == "" || card.Background == nil || FindAvatarPreset(card.Avatar.PresetID) == nil {
					t.Errorf("candidate has missing required data: %+v", card)
				}
			}
			assertTSJSON(t, cards, tt.hash)
			assertTSJSON(t, GenerateCandidates(input), tt.hash)
		})
	}
}
