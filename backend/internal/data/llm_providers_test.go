package data

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestLlmProviderRegistry(t *testing.T) {
	if len(LlmProviders) != 11 || CustomProviderID != "custom" {
		t.Fatalf("providers = %d, custom ID = %q", len(LlmProviders), CustomProviderID)
	}
	idPattern := regexp.MustCompile(`^[a-z0-9_-]+$`)
	seen := map[string]bool{}
	for i := range LlmProviders {
		provider := &LlmProviders[i]
		if !idPattern.MatchString(provider.ID) || seen[provider.ID] {
			t.Errorf("invalid or duplicate provider ID: %q", provider.ID)
		}
		seen[provider.ID] = true
		if strings.TrimSpace(provider.Label) == "" || provider.Models == nil {
			t.Errorf("missing label or models array for %q", provider.ID)
		}
		if provider.ID == CustomProviderID {
			if provider.BaseURL != "" {
				t.Errorf("custom provider has a default URL: %q", provider.BaseURL)
			}
		} else if !strings.HasPrefix(provider.BaseURL, "https://") || strings.HasSuffix(provider.BaseURL, "/") {
			t.Errorf("unexpected base URL for %q: %q", provider.ID, provider.BaseURL)
		}
		if got := ResolveLlmProvider(provider.ID); got != provider {
			t.Errorf("could not resolve %q", provider.ID)
		}
		if got := DetectLlmProviderID(provider.BaseURL); got != provider.ID {
			t.Errorf("DetectLlmProviderID(%q) = %q, want %q", provider.BaseURL, got, provider.ID)
		}
	}
	for _, id := range []string{CustomProviderID, "deepseek", "moonshot", "stepfun"} {
		if !seen[id] {
			t.Errorf("missing required provider %q", id)
		}
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	for _, tt := range []struct{ name, raw, want string }{
		{"space and trailing slash", " https://api.moonshot.cn/v1/ ", "https://api.moonshot.cn/v1"},
		{"chat completions", "https://api.deepseek.com/v1/chat/completions", "https://api.deepseek.com/v1"},
		{"models", "https://api.deepseek.com/v1/models/", "https://api.deepseek.com/v1"},
		{"empty", "", ""},
		{"slashes only", "\t//// ", ""},
		{"case and ECMAScript whitespace", "\ufeff https://Example.com/v1/MODELS/CHAT/COMPLETIONS/// \u2028", "https://Example.com/v1"},
		{"non-JS whitespace retained", "\u0085https://Example.com/v1/", "\u0085https://Example.com/v1"},
		{"does not loop over suffixes", "https://api.deepseek.com/v1/chat/completions/models", "https://api.deepseek.com/v1/chat/completions"},
		{"last slash cleanup", "https://api.deepseek.com//Chat/Completions//", "https://api.deepseek.com"},
		{"query and fragment prevent match", "https://api.deepseek.com/MODELS?x=1#t", "https://api.deepseek.com/MODELS?x=1#t"},
		{"line break before final slash", "https://api.deepseek.com/models\n/", "https://api.deepseek.com/models\n"},
		{"ASCII case-insensitivity only", "https://api.deepseek.com/v1/modelſ", "https://api.deepseek.com/v1/modelſ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeBaseURL(tt.raw); got != tt.want {
				t.Fatalf("NormalizeBaseURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestModelsURLFor(t *testing.T) {
	for _, tt := range []struct{ base, want string }{
		{"https://api.moonshot.cn/v1", "https://api.moonshot.cn/v1/models"},
		{" https://api.deepseek.com/v1/CHAT/COMPLETIONS/ ", "https://api.deepseek.com/v1/models"},
		{"https://api.deepseek.com/v1/models", "https://api.deepseek.com/v1/models"},
		{"", "/models"},
	} {
		t.Run(tt.base, func(t *testing.T) {
			if got := ModelsURLFor(tt.base); got != tt.want {
				t.Fatalf("ModelsURLFor(%q) = %q, want %q", tt.base, got, tt.want)
			}
		})
	}
	for _, path := range []string{"experimental/models", "/experimental/models"} {
		if got := ModelsURLForPath("https://example.com/v1/", path); got != "https://example.com/v1/experimental/models" {
			t.Errorf("ModelsURLForPath(..., %q) = %q", path, got)
		}
	}
}

func TestDetectLlmProviderID(t *testing.T) {
	for _, tt := range []struct{ name, base, want string }{
		{"moonshot", "https://api.moonshot.cn/v1", "moonshot"},
		{"deepseek endpoint", "https://api.deepseek.com/v1/chat/completions", "deepseek"},
		{"unknown", "https://llm.example.com/v1", CustomProviderID},
		{"empty", "", CustomProviderID},
		{"invalid", "not a url", CustomProviderID},
		{"case, path and port", " HTTPS://API.DEEPSEEK.COM:443/some/path ", "deepseek"},
		{"host with userinfo", "https://user:pass@api.deepseek.com/v1", "deepseek"},
		{"host only, not a policy check", "http://api.deepseek.com:065535/v1", "deepseek"},
		{"invalid port", "https://api.deepseek.com:65536", CustomProviderID},
		{"hostname, not prefix", "https://api.deepseek.com.evil.example/v1", CustomProviderID},
		{"hostname, not userinfo", "https://api.deepseek.com@evil.example/v1", CustomProviderID},
		{"trailing dot preserved", "https://api.deepseek.com.", CustomProviderID},
		{"invalid IP literal", "https://[api.deepseek.com]", CustomProviderID},
		{"relative URL", "//api.deepseek.com/v1", CustomProviderID},
		{"special scheme no slashes", "https:api.deepseek.com/v1", "deepseek"},
		{"special scheme backslashes", `https:\api.deepseek.com\v1`, "deepseek"},
		{"interior TAB", "https://api.deep\tseek.com/v1", "deepseek"},
		{"path escapes do not change hostname", "https://api.deepseek.com/v1/%", "deepseek"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetectLlmProviderID(tt.base); got != tt.want {
				t.Fatalf("DetectLlmProviderID(%q) = %q, want %q", tt.base, got, tt.want)
			}
		})
	}
}

func TestResolveLlmProvider(t *testing.T) {
	for _, tt := range []struct{ id, wantID, wantBase string }{
		{"deepseek", "deepseek", "https://api.deepseek.com/v1"},
		{" \uFEFFstepfun\t", "stepfun", "https://api.stepfun.com/step_plan/v1"},
		{"custom", "custom", ""},
		{"DeepSeek", "", ""},
		{"missing", "", ""},
		{"", "", ""},
	} {
		t.Run(tt.id, func(t *testing.T) {
			p := ResolveLlmProvider(tt.id)
			if tt.wantID == "" {
				if p != nil {
					t.Fatalf("ResolveLlmProvider(%q) = %v, want nil", tt.id, p)
				}
			} else if p == nil || p.ID != tt.wantID || p.BaseURL != tt.wantBase {
				t.Fatalf("ResolveLlmProvider(%q) = %v, want %s and %s", tt.id, p, tt.wantID, tt.wantBase)
			}
		})
	}
}

func TestProviderFallbackModels(t *testing.T) {
	for _, tt := range []struct {
		id   string
		want []string
	}{
		{"deepseek", []string{"deepseek-chat", "deepseek-reasoner"}},
		{" moonshot ", []string{"kimi-k3", "kimi-k2.6", "kimi-k2.7-code", "kimi-k2.7-code-highspeed"}},
		{"stepfun", []string{"step-5-preview"}},
		{"zhipu", []string{}},
		{CustomProviderID, []string{}},
		{"unknown", []string{}},
		{"", []string{}},
	} {
		t.Run(tt.id, func(t *testing.T) {
			got := ProviderFallbackModels(tt.id)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ProviderFallbackModels(%q) = %#v, want %#v", tt.id, got, tt.want)
			}
			if provider := ResolveLlmProvider(tt.id); provider != nil && !reflect.DeepEqual(got, provider.Models) {
				t.Fatalf("fallbacks %q disagree with registered models %q", got, provider.Models)
			}
		})
	}
}
