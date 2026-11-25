package data

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"interview/backend/internal/types"
)

func cardIDs(cards []types.RoleCard) []string {
	ids := make([]string, len(cards))
	for i, card := range cards {
		ids[i] = card.ID
	}
	return ids
}

func TestResolveRoleCards(t *testing.T) {
	for _, tt := range []struct {
		name      string
		ids, want []string
		hash      string
	}{
		{"source order", []string{"hr_manager", "not_exist", "value_investor"}, []string{"hr_manager", "value_investor"}, ""},
		{"duplicates and legacy JSON", []string{"hr_manager", "not_exist", "value_investor", "ib_analyst", "hr_manager", HostCardID}, []string{"hr_manager", "value_investor", "ib_analyst", "hr_manager"}, "4fb943edc837d2d5a613b38391a361ec871b5a94c81a6b0ee8a738f37c2b5f5f"},
		{"strict IDs", []string{"TECH_VISIONARY", " hr_manager", "char1", HostCardID}, nil, ""},
		{"no IDs", nil, nil, ""},
		{"empty list", []string{}, nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cards := ResolveRoleCards(tt.ids)
			if got := cardIDs(cards); !slices.Equal(got, tt.want) {
				t.Fatalf("role IDs = %v, want %v", got, tt.want)
			}
			if len(tt.want) == 0 {
				if b, err := json.Marshal(cards); err != nil || string(b) != "[]" {
					t.Fatalf("empty roles JSON = %s (%v), want []", b, err)
				}
			}
			if tt.hash != "" {
				assertTSJSON(t, cards, tt.hash)
			}
		})
	}
}

func TestCreateRNG(t *testing.T) {
	for _, tt := range []struct {
		seed int64
		want [3]float64
	}{
		{0, [3]float64{0.26642920868471265, 0.0003297457005828619, 0.2232720274478197}},
		{42, [3]float64{0.6011037519201636, 0.44829055899754167, 0.8524657934904099}},
		{-1, [3]float64{0.8964226141106337, 0.189478256739676, 0.7156526781618595}},
		{1 << 32, [3]float64{0.26642920868471265, 0.0003297457005828619, 0.2232720274478197}},
	} {
		t.Run(fmt.Sprint(tt.seed), func(t *testing.T) {
			next := CreateRNG(tt.seed)
			if got := [3]float64{next(), next(), next()}; got != tt.want {
				t.Fatalf("RNG = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAutoSelectRolesWithSeed(t *testing.T) {
	for _, tt := range []struct{ industry, hash string }{
		{"tech", "94f5926cbdeee007d86d128b53142933a81ed602ab1abf636c8eb4752e70ed2b"},
		{"finance", "d11e549c0ba5e74785e83485b9e5edae2b3f683971cc7b69ad3aa2043e42f4da"},
		{"consulting", "7907afbab3e5a5a3e726726d3a65d0d32323d62413b84b43b73f033e6e328c38"},
		{"fmcg", "605375ecb0d55c9b89cbc1b6c5d06ee588e7ca70b1cec9cd7b5bd47f68f18a9a"},
		{"manufacturing", "9ed47a3e2715ddc88cb98bf58391ab3c7557ca72cc2537c07246241c5bd24faa"},
		{"medical_education", "d667a2c2cd8a5649a03bcd23bb7b9f178ac46209fd7fdca625a29c3909637dab"},
		{"hr", "c5b8f4e5a5a3e177d56190ed2518a13d533ca2213a82372d4b8e4b6caeef245c"},
		{"internet", "b0fd9336d1cc10188426cfba97d8522ef4a22c9512a6e1f3a4283a27eb7214b2"},
	} {
		t.Run(tt.industry, func(t *testing.T) {
			idsBySeed := make([][]string, 0, 200)
			for seed := int64(1); seed <= 200; seed++ {
				cards := AutoSelectRolesWithSeed(tt.industry, seed)
				if len(cards) != 3 || len(ValidateSelection(cards)) != 0 {
					t.Fatalf("seed=%d: got %v, violations=%v", seed, cardIDs(cards), ValidateSelection(cards))
				}
				if tt.industry == "tech" && !slices.ContainsFunc(cards, func(c types.RoleCard) bool { return c.Industry == "tech" }) {
					t.Fatalf("seed=%d: missing tech card", seed)
				}
				idsBySeed = append(idsBySeed, cardIDs(cards))
			}
			assertTSJSON(t, idsBySeed, tt.hash)
			if got := cardIDs(AutoSelectRolesWithSeed(tt.industry, 42)); !slices.Equal(got, idsBySeed[41]) {
				t.Fatalf("seed=42 not reproducible: %v != %v", got, idsBySeed[41])
			}
		})
	}
}

func TestAutoSelectPanelWithSeed(t *testing.T) {
	if DefaultPanelSize != 2 {
		t.Fatalf("default panel size = %d, want 2", DefaultPanelSize)
	}
	for _, tt := range []struct {
		industry  string
		seeds     int64
		countArgs []int
		want      []string // first seed where specified
	}{
		{"tech", 50, nil, nil},
		{"finance", 50, nil, nil},
		{"consulting", 50, nil, nil},
		{"hr", 50, nil, nil},
		{"finance", 30, []int{2}, []string{"value_investor", "ib_analyst"}},
		{"finance", 30, []int{3}, []string{"value_investor", "ib_analyst", "supply_chain_master"}},
		{"tech", 50, []int{3}, nil},
	} {
		t.Run(fmt.Sprintf("%s-%v", tt.industry, tt.countArgs), func(t *testing.T) {
			wantSize := 2
			if len(tt.countArgs) > 0 {
				wantSize = tt.countArgs[0]
			}
			for seed := int64(1); seed <= tt.seeds; seed++ {
				cards := AutoSelectPanelWithSeed(tt.industry, seed, tt.countArgs...)
				if len(cards) != wantSize || len(ValidatePanelSelection(cards, wantSize)) != 0 {
					t.Fatalf("seed=%d: got %v, violations=%v", seed, cardIDs(cards), ValidatePanelSelection(cards, wantSize))
				}
				if cards[0].Industry != tt.industry {
					t.Fatalf("seed=%d: first panel card %q is not from %s", seed, cards[0].ID, tt.industry)
				}
				if seed == 1 && tt.want != nil && !slices.Equal(cardIDs(cards), tt.want) {
					t.Fatalf("seed 1 IDs = %v, want %v", cardIDs(cards), tt.want)
				}
			}
		})
	}
}

func TestAutoSelectUnseeded(t *testing.T) {
	for range 20 {
		if cards := AutoSelectRoles("tech"); len(cards) != 3 || len(ValidateSelection(cards)) != 0 {
			t.Fatalf("invalid random role selection: %v", cardIDs(cards))
		}
		if cards := AutoSelectPanel("tech"); len(cards) != 2 || len(ValidatePanelSelection(cards)) != 0 {
			t.Fatalf("invalid random panel: %v", cardIDs(cards))
		}
	}
}

func TestValidateSelection(t *testing.T) {
	good := ResolveRoleCards([]string{"tech_visionary", "product_legend", "supply_chain_master"})
	realtimeDup := ResolveRoleCards([]string{"ib_analyst", "product_legend", "supply_chain_master"})
	realtimeDup[1].Voice.RealtimeVoiceID = " elegantgentle-female "
	for _, tt := range []struct {
		name  string
		cards []types.RoleCard
		want  []SelectionViolation
	}{
		{"valid", good, []SelectionViolation{}},
		{"wrong count", good[:2], []SelectionViolation{{"count", "每场必须选择 3 个角色"}}},
		{"two high conflict and shared voice", ResolveRoleCards([]string{"tech_visionary", "crypto_pioneer", "strategy_consultant"}), []SelectionViolation{
			{"voice_unique", "3 个角色音色不能重复"},
			{"personality_mix", "性格需互补：1 高冲突 + 1 高协作 + 1 中立"},
		}},
		{"realtime alias collision", realtimeDup, []SelectionViolation{{"realtime_voice_unique", "3 个角色解析后的实时音色重复。换复刻音色时直接替换 voice id，并保证每人不同"}}},
		{"all duplicates", []types.RoleCard{good[0], good[0], good[0]}, []SelectionViolation{
			{"voice_unique", "3 个角色音色不能重复"},
			{"avatar_unique", "3 个角色形象不能重复"},
			{"strategy_unique", "3 个角色发言策略不能重复"},
			{"personality_mix", "性格需互补：1 高冲突 + 1 高协作 + 1 中立"},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateSelection(tt.cards); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidatePanelSelection(t *testing.T) {
	good := ResolveRoleCards([]string{"tech_visionary", "product_legend", "supply_chain_master"})
	noPersonalityMix := ResolveRoleCards([]string{"tech_visionary", "ib_analyst", "value_investor"})
	noPersonalityMix[1].Persona.ConflictStrategy = noPersonalityMix[0].Persona.ConflictStrategy
	avatarDup := slices.Clone(good)
	avatarDup[1].Avatar.PresetID = avatarDup[0].Avatar.PresetID
	realtimeDup := slices.Clone(good)
	realtimeDup[0].Voice.RealtimeVoiceID = "yuanqinansheng" // supply_chain_master 使用旧 TTS ID。
	for _, tt := range []struct {
		name     string
		cards    []types.RoleCard
		expected []int
		want     []SelectionViolation
	}{
		{"valid three", good, nil, []SelectionViolation{}},
		{"valid two", good[:2], nil, []SelectionViolation{}},
		{"explicit two", good[:2], []int{2}, []SelectionViolation{}},
		{"no personality or strategy constraint", noPersonalityMix, nil, []SelectionViolation{}},
		{"voice duplicate", ResolveRoleCards([]string{"tech_visionary", "crypto_pioneer", "product_legend"}), nil, []SelectionViolation{{"voice_unique", "面试官音色不能重复"}}},
		{"avatar duplicate", avatarDup, nil, []SelectionViolation{{"avatar_unique", "面试官形象不能重复"}}},
		{"realtime alias collision", realtimeDup, nil, []SelectionViolation{{"realtime_voice_unique", "面试官解析后的实时音色重复。换复刻音色时直接替换 voice id，并保证每人不同"}}},
		{"expected three", good[:2], []int{3}, []SelectionViolation{{"count", "结构化单面需选择 3 位面试官"}}},
		{"one card", good[:1], nil, []SelectionViolation{{"count", "结构化单面需选择 2 或 3 位面试官（默认 2）"}}},
		{"four cards", append(slices.Clone(good), good[0]), nil, []SelectionViolation{{"count", "结构化单面需选择 2 或 3 位面试官（默认 2）"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidatePanelSelection(tt.cards, tt.expected...); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRealtimeVoiceID(t *testing.T) {
	for _, tt := range []struct{ voice, explicit, want string }{
		{"zhengpaiqingnian", "", "zhengpaiqingnian"},
		{"ganliannvsheng", "", "elegantgentle-female"},
		{"shuangkuainansheng", "\t", "yuanqinansheng"},
		{"livelybreezy-female", "", "livelybreezy-female"},
		{"clone_user_voice_42", "", "clone_user_voice_42"},
		{"shenchennanyin", " \ufeffclone_host_01 ", "clone_host_01"},
		{HostCard.Voice.VoiceID, HostCard.Voice.RealtimeVoiceID, "linjiajiejie"},
	} {
		t.Run(tt.voice, func(t *testing.T) {
			got := realtimeVoiceID(types.RoleVoice{VoiceID: tt.voice, RealtimeVoiceID: tt.explicit})
			if got != tt.want {
				t.Fatalf("realtime voice = %q, want %q", got, tt.want)
			}
		})
	}
}
