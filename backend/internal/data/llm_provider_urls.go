package data

import (
	"net/url"
	"strconv"
	"strings"
)

var llmProvidersByID = func() map[string]*LlmProvider {
	byID := make(map[string]*LlmProvider, len(LlmProviders))
	for i := range LlmProviders {
		byID[LlmProviders[i].ID] = &LlmProviders[i]
	}
	return byID
}()

// ResolveLlmProvider 查找厂商 ID（忽略首尾空白，区分大小写）。
func ResolveLlmProvider(id string) *LlmProvider {
	return llmProvidersByID[trimJSWhitespace(id)]
}

// NormalizeBaseURL 去掉首尾空白、尾部斜杠及粘贴进来的端点后缀。
func NormalizeBaseURL(raw string) string {
	base := strings.TrimRight(trimJSWhitespace(raw), "/")
	base = trimASCIIFoldSuffix(base, "/chat/completions")
	base = trimASCIIFoldSuffix(base, "/models")
	return strings.TrimRight(base, "/")
}

// ModelsURLFor 返回归一化的 base URL 对应的 /models 端点。
func ModelsURLFor(baseURL string) string {
	return ModelsURLForPath(baseURL, "/models")
}

// ModelsURLForPath 对应 TS modelsUrlFor 的可选 modelsPath 参数。
func ModelsURLForPath(baseURL, modelsPath string) string {
	if !strings.HasPrefix(modelsPath, "/") {
		modelsPath = "/" + modelsPath
	}
	return NormalizeBaseURL(baseURL) + modelsPath
}

// DetectLlmProviderID 仅按解析后的 hostname 匹配厂商；未识别时返回 custom。
// 它只用于识别厂商，不检查该 URL 是否可以用于发请求。
func DetectLlmProviderID(baseURL string) string {
	host := providerHostname(NormalizeBaseURL(baseURL))
	if host != "" {
		for _, provider := range LlmProviders {
			if host == providerHostname(provider.BaseURL) {
				return provider.ID
			}
		}
	}
	return CustomProviderID
}

var urlWhitespace = strings.NewReplacer("\t", "", "\r", "", "\n", "")

func providerHostname(raw string) string {
	// WHATWG URL 忽略首尾 C0 控制字符/空格及中间的 TAB、CR、LF。
	raw = urlWhitespace.Replace(strings.TrimFunc(raw, func(r rune) bool { return r <= ' ' }))
	scheme, rest, ok := strings.Cut(raw, ":")
	if !ok {
		return ""
	}
	switch strings.ToLower(scheme) {
	case "http", "https", "ftp", "ws", "wss":
		// 这些协议允许缺省或多写斜杠，并将反斜杠视为斜杠。
		rest = "//" + strings.TrimLeft(strings.ReplaceAll(rest, `\`, "/"), "/")
	case "file":
		rest = strings.ReplaceAll(rest, `\`, "/")
	}
	authority, ok := strings.CutPrefix(rest, "//")
	if !ok {
		return ""
	}
	// 只解析 authority，路径中的无效转义（例如 %）不影响 WHATWG hostname。
	if end := strings.IndexAny(authority, "/?#"); end >= 0 {
		authority = authority[:end]
	}
	u, err := url.Parse(scheme + "://" + authority)
	// 注册表里没有 IP 字面量；方括号也不能让非 IP 域名命中。
	if err != nil || !u.IsAbs() || u.Host == "" || strings.HasPrefix(u.Host, "[") {
		return ""
	}
	if u.Scheme == "file" && (u.User != nil || strings.Contains(u.Host, ":")) {
		return ""
	}
	if port := strings.TrimLeft(u.Port(), "0"); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return ""
		}
	}
	return strings.ToLower(u.Hostname())
}

// ProviderFallbackModels 返回离线兜底模型；无模型时返回空数组而非 nil。
func ProviderFallbackModels(id string) []string {
	if provider := ResolveLlmProvider(id); provider != nil && provider.Models != nil {
		return provider.Models
	}
	return []string{}
}

func trimJSWhitespace(s string) string {
	// ECMAScript String.trim 的 WhiteSpace 和 LineTerminator（包含 BOM，不包含 NEL）。
	return strings.Trim(s, "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff")
}

// TS 的非 Unicode /i 后缀正则对这些 ASCII 字符只进行 ASCII 大小写匹配。
func trimASCIIFoldSuffix(s, suffix string) string {
	start := len(s) - len(suffix)
	if start < 0 {
		return s
	}
	for i := 0; i < len(suffix); i++ {
		c := s[start+i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != suffix[i] {
			return s
		}
	}
	return s[:start]
}
