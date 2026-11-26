package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interview/backend/internal/data"
)

const (
	modelsTimeout = 15 * time.Second
	maxModels     = 300
)

// ListModelsInput 与 TS ListModelsInput 对齐。
type ListModelsInput struct {
	BaseURL  string
	APIKey   string
	Provider string
}

// ListModelsResult 与 TS ListModelsResult JSON 对齐。
type ListModelsResult struct {
	OK             bool     `json:"ok"`
	BaseURL        string   `json:"baseUrl"`
	Provider       string   `json:"provider"`
	Models         []string `json:"models"`
	FallbackModels []string `json:"fallbackModels"`
	Status         int      `json:"status,omitempty"`
	LatencyMs      int64    `json:"latencyMs"`
	KeySource      string   `json:"keySource"` // draft | env | none
	Error          string   `json:"error,omitempty"`
}

var ipv4Re = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)

// isBlockedHost 内网/回环/链路本地/云元数据地址（SSRF 防护，对齐 TS）。
func isBlockedHost(hostname string) bool {
	host := strings.ToLower(strings.Trim(hostname, "[]"))
	if host == "" {
		return true
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") {
		return true
	}
	if host == "::1" || host == "0:0:0:0:0:0:0:1" {
		return true
	}
	if regexp.MustCompile(`^f[cd][0-9a-f]{2}:`).MatchString(host) ||
		regexp.MustCompile(`^fe[89ab][0-9a-f]:`).MatchString(host) {
		return true
	}
	m := ipv4Re.FindStringSubmatch(host)
	if m == nil {
		// 非字面量 IP：解析后仍要拦内网（比 TS 更严，只加强不削弱）。
		if ips, err := net.LookupIP(host); err == nil {
			for _, ip := range ips {
				if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
					return true
				}
			}
		}
		return false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	if a == 10 || a == 127 || a == 0 {
		return true
	}
	if a == 169 && b == 254 {
		return true
	}
	if a == 192 && b == 168 {
		return true
	}
	if a == 172 && b >= 16 && b <= 31 {
		return true
	}
	return false
}

func assertPublicEndpoint(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("base URL 不合法：%s", rawURL)
	}
	if parsed.Scheme != "https" {
		return nil, fmt.Errorf("base URL 必须是 https（明文 http 会把 key 暴露在链路上）")
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("base URL 不能带账号密码")
	}
	if isBlockedHost(parsed.Hostname()) {
		return nil, fmt.Errorf("base URL 指向内网地址（%s），已拒绝", parsed.Hostname())
	}
	return parsed, nil
}

func collectModelIDs(value any, out *[]string, depth int) {
	if depth > 6 || value == nil {
		return
	}
	switch v := value.(type) {
	case string:
		if id := strings.TrimSpace(v); id != "" {
			*out = append(*out, id)
		}
	case []any:
		for _, item := range v {
			collectModelIDs(item, out, depth+1)
		}
	case map[string]any:
		for _, key := range []string{"id", "name", "model", "model_id"} {
			if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
				*out = append(*out, strings.TrimSpace(s))
				break
			}
		}
		for _, key := range []string{"data", "models", "result", "items", "list", "model_list"} {
			if child, ok := v[key]; ok {
				collectModelIDs(child, out, depth+1)
			}
		}
	}
}

// NormalizeModelList 去重 + 稳定排序 + 截断。
func NormalizeModelList(ids []string) []string {
	seen := make(map[string]bool)
	// 必须是非 nil 切片：ListModelsResult.Models 没有 omitempty，
	// nil 会序列化成 null，前端 models.map(...) 直接抛。TS 侧恒回 []。
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || len(id) > 200 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	if len(out) > maxModels {
		out = out[:maxModels]
	}
	return out
}

// ListModels 一次 GET {baseUrl}/models，拿回厂商真实可用模型列表。
func (c *Client) ListModels(ctx context.Context, input ListModelsInput) ListModelsResult {
	started := time.Now()
	providerID := strings.TrimSpace(input.Provider)
	if providerID == "" {
		providerID = data.DetectLlmProviderID(input.BaseURL)
	}
	provider := data.ResolveLlmProvider(providerID)
	baseURL := input.BaseURL
	if baseURL == "" {
		baseURL = c.env("DEEPSEEK_BASE_URL")
	}
	if baseURL == "" && provider != nil {
		baseURL = provider.BaseURL
	}
	baseURL = data.NormalizeBaseURL(baseURL)
	draftKey := strings.TrimSpace(input.APIKey)
	envKey := c.env("DEEPSEEK_API_KEY")
	apiKey := draftKey
	if apiKey == "" {
		apiKey = envKey
	}
	keySource := "none"
	if draftKey != "" {
		keySource = "draft"
	} else if envKey != "" {
		keySource = "env"
	}
	fallbackID := providerID
	if providerID == data.CustomProviderID {
		fallbackID = data.DetectLlmProviderID(baseURL)
	}
	fallbackModels := data.ProviderFallbackModels(fallbackID)
	if fallbackModels == nil {
		fallbackModels = []string{}
	}

	fail := func(msg string, status int) ListModelsResult {
		return ListModelsResult{
			OK: false, BaseURL: baseURL, Provider: providerID,
			Models: []string{}, FallbackModels: fallbackModels,
			LatencyMs: time.Since(started).Milliseconds(), KeySource: keySource,
			Error: msg, Status: status,
		}
	}

	if baseURL == "" {
		return fail("请先填 Base URL", 0)
	}
	if apiKey == "" {
		return fail("请先填 API Key（或配置服务端 DEEPSEEK_API_KEY）", 0)
	}
	endpoint := data.ModelsURLFor(baseURL)
	if _, err := assertPublicEndpoint(endpoint); err != nil {
		return fail(err.Error(), 0)
	}

	ctx, cancel := context.WithTimeout(ctx, modelsTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fail(err.Error(), 0)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fail(fmt.Sprintf("请求超时（%dms）", modelsTimeout.Milliseconds()), 0)
		}
		return fail(err.Error(), 0)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	text := string(body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := text
		if len(msg) > 300 {
			msg = msg[:300]
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fail(msg, resp.StatusCode)
	}
	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fail("上游返回的不是 JSON，无法解析模型列表（该端点可能不兼容 GET /models）", resp.StatusCode)
	}
	var ids []string
	collectModelIDs(parsed, &ids, 0)
	models := NormalizeModelList(ids)
	if len(models) == 0 {
		return fail("上游没有返回任何模型（GET /models 可能需要额外权限，或模型名来自控制台）", resp.StatusCode)
	}
	return ListModelsResult{
		OK: true, BaseURL: baseURL, Provider: providerID,
		Models: models, FallbackModels: fallbackModels,
		Status: resp.StatusCode, LatencyMs: time.Since(started).Milliseconds(), KeySource: keySource,
	}
}
