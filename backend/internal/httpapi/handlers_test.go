package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"interview/backend/internal/config"
)

const publicIP = "203.0.113.9"

// doJSONFrom 带 X-Forwarded-For 与自定义头发请求（模拟反代后的真实客户端 IP）。
func doJSONFrom(t *testing.T, ts *httptest.Server, method, path, ip string, headers map[string]string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if ip != "" {
		req.Header.Set("X-Forwarded-For", ip)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// 回归：设置页写保护 —— 未配 SETTINGS_ADMIN_TOKEN 时公网地址必须 403，
// 内网地址放行。这是唯一挡住「公网改 LLM key」的闸门。
func TestSettingsWriteGateByAddress(t *testing.T) {
	_, ts := newTestServer(t)

	// 公网 IP：拒绝
	code, m := doJSONFrom(t, ts, http.MethodPost, "/api/settings", publicIP, nil,
		map[string]any{"values": map[string]any{"DEEPSEEK_MODEL": "evil"}})
	if code != http.StatusForbidden || m["error"] != "FORBIDDEN" {
		t.Fatalf("公网写设置应 403，实际 %d %v", code, m)
	}

	// 内网 IP：放行
	code, m = doJSONFrom(t, ts, http.MethodPost, "/api/settings", "127.0.0.1", nil,
		map[string]any{"values": map[string]any{"DEEPSEEK_MODEL": "kimi-k3"}})
	if code != http.StatusOK || m["ok"] != true {
		t.Fatalf("内网写设置应 200，实际 %d %v", code, m)
	}
}

// 回归：配了 SETTINGS_ADMIN_TOKEN 后，地址不再豁免 —— 必须带对令牌。
func TestSettingsWriteGateByToken(t *testing.T) {
	t.Setenv("SETTINGS_ADMIN_TOKEN", "s3cret-token")
	_, ts := newTestServer(t)

	// 内网但没带令牌：拒绝（令牌优先于地址）
	code, m := doJSONFrom(t, ts, http.MethodPost, "/api/settings", "127.0.0.1", nil,
		map[string]any{"values": map[string]any{"DEEPSEEK_MODEL": "x"}})
	if code != http.StatusForbidden {
		t.Fatalf("配了令牌后内网也必须带令牌，实际 %d %v", code, m)
	}

	// 带错令牌：拒绝
	code, _ = doJSONFrom(t, ts, http.MethodPost, "/api/settings", "127.0.0.1",
		map[string]string{"x-admin-token": "wrong"}, map[string]any{"values": map[string]any{"DEEPSEEK_MODEL": "x"}})
	if code != http.StatusForbidden {
		t.Fatalf("错令牌应 403，实际 %d", code)
	}

	// 带对令牌：放行
	code, m = doJSONFrom(t, ts, http.MethodPost, "/api/settings", publicIP,
		map[string]string{"x-admin-token": "s3cret-token"}, map[string]any{"values": map[string]any{"DEEPSEEK_MODEL": "kimi-k3"}})
	if code != http.StatusOK || m["ok"] != true {
		t.Fatalf("对令牌应 200，实际 %d %v", code, m)
	}
}

// 回归：设置页 GET 必须回 authorized 标记，且密钥类字段不回显原文。
func TestSettingsGetHidesSecrets(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "sk-super-secret-value")
	_, ts := newTestServer(t)

	code, m := doJSONFrom(t, ts, http.MethodGet, "/api/settings", "127.0.0.1", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/settings = %d", code)
	}
	if m["authorized"] != true {
		t.Fatalf("内网应 authorized=true，实际 %v", m["authorized"])
	}
	raw := mustJSON(t, m)
	if strings.Contains(raw, "sk-super-secret-value") {
		t.Fatal("设置页回显了 API key 原文")
	}

	// 公网：authorized=false 且带 authReason
	code, m = doJSONFrom(t, ts, http.MethodGet, "/api/settings", publicIP, nil, nil)
	if code != http.StatusOK || m["authorized"] != false {
		t.Fatalf("公网应 authorized=false，实际 %d %v", code, m["authorized"])
	}
	if m["authReason"] == nil {
		t.Fatal("公网应带 authReason")
	}
}

// 回归：支付宝 / 安全令牌属于管理后台 —— 用户配置页看不到，也写不进去。
func TestSettingsAdminOnlyKeys(t *testing.T) {
	srv, ts := newTestServer(t)

	code, m := doJSONFrom(t, ts, http.MethodGet, "/api/settings", "127.0.0.1", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/settings = %d", code)
	}
	raw := mustJSON(t, m)
	for _, hidden := range []string{"ALIPAY_APP_ID", "ALIPAY_PRIVATE_KEY", "SETTINGS_ADMIN_TOKEN"} {
		if strings.Contains(raw, hidden) {
			t.Fatalf("用户配置页泄露了管理项 %s", hidden)
		}
	}
	groups, _ := m["groups"].([]any)
	if len(groups) != len(config.PublicGroups) {
		t.Fatalf("用户配置页分组数 = %d, want %d", len(groups), len(config.PublicGroups))
	}

	// 用户配置页写支付宝：403，且不落盘。
	code, m = doJSONFrom(t, ts, http.MethodPost, "/api/settings", "127.0.0.1", nil,
		map[string]any{"values": map[string]any{"ALIPAY_APP_ID": "2021000000000009"}})
	if code != http.StatusForbidden || m["error"] != "ADMIN_ONLY_CONFIG" {
		t.Fatalf("用户配置页写支付宝应 403 ADMIN_ONLY_CONFIG，实际 %d %v", code, m)
	}
	if got := srv.Config.Load().Get("ALIPAY_APP_ID"); got != "" {
		t.Fatalf("用户配置页写入了支付宝 AppID: %q", got)
	}

	// 管理后台写支付宝：允许。
	code, m = doJSONFrom(t, ts, http.MethodPost, "/api/settings?scope=admin", "127.0.0.1", nil,
		map[string]any{"values": map[string]any{"ALIPAY_APP_ID": "2021000000000009"}})
	if code != http.StatusOK || m["ok"] != true {
		t.Fatalf("管理后台写支付宝应 200，实际 %d %v", code, m)
	}
	if got := srv.Config.Load().Get("ALIPAY_APP_ID"); got != "2021000000000009" {
		t.Fatalf("管理后台未写入支付宝 AppID: %q", got)
	}
}

// 回归：管理后台 scope 未授权时 403，不能靠 scope=admin 绕过令牌。
func TestSettingsAdminScopeRequiresAuth(t *testing.T) {
	t.Setenv("SETTINGS_ADMIN_TOKEN", "s3cret-token")
	_, ts := newTestServer(t)

	code, m := doJSONFrom(t, ts, http.MethodGet, "/api/settings?scope=admin", publicIP, nil, nil)
	if code != http.StatusForbidden || m["error"] != "FORBIDDEN" {
		t.Fatalf("公网未带令牌读管理配置应 403，实际 %d %v", code, m)
	}
	if m["tokenRequired"] != true {
		t.Fatalf("403 应提示需要令牌: %v", m)
	}

	code, m = doJSONFrom(t, ts, http.MethodGet, "/api/settings?scope=admin", publicIP,
		map[string]string{"x-admin-token": "s3cret-token"}, nil)
	if code != http.StatusOK || m["scope"] != "admin" {
		t.Fatalf("带令牌读管理配置应 200，实际 %d %v", code, m)
	}
}

// 回归：数据库由部署环境固定 —— 页面写入必须 400，只读回显主机且不泄露密码。
func TestSettingsDatabaseIsReadOnly(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://gouser:sup3rsecret@47.116.3.23:5432/godb?sslmode=verify-full")
	_, ts := newTestServer(t)

	code, m := doJSONFrom(t, ts, http.MethodPost, "/api/settings", "127.0.0.1", nil,
		map[string]any{"values": map[string]any{"DATABASE_URL": "postgres://evil:evil@127.0.0.1:5432/x"}})
	if code != http.StatusBadRequest || m["error"] != "LOCKED_CONFIG" {
		t.Fatalf("数据库写入应 400 LOCKED_CONFIG，实际 %d %v", code, m)
	}

	code, m = doJSONFrom(t, ts, http.MethodGet, "/api/settings?scope=admin", "127.0.0.1", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/settings?scope=admin = %d", code)
	}
	db, ok := m["database"].(map[string]any)
	if !ok || db["configured"] != true || db["host"] != "47.116.3.23" || db["port"] != float64(5432) {
		t.Fatalf("数据库目标回显错误: %v", m["database"])
	}
	if !strings.Contains(mustJSON(t, db), "verify-full") {
		t.Fatalf("数据库 SSL 模式未回显: %v", db)
	}
	if strings.Contains(mustJSON(t, db), "sup3rsecret") {
		t.Fatal("数据库目标回显了密码")
	}

	code, m = doJSONFrom(t, ts, http.MethodGet, "/api/settings", publicIP, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/settings(public) = %d", code)
	}
	if m["database"] != nil {
		t.Fatalf("用户配置页不应返回数据库信息: %v", m["database"])
	}
}

// 回归：退款 / 关单必须要求 ALIPAY_ADMIN_TOKEN（配了支付但没配令牌时直接 403）。
func TestPayAdminEndpointsRequireToken(t *testing.T) {
	privPEM, pubB64 := testKeys(t)
	t.Setenv("ALIPAY_APP_ID", "2021000000000001")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	_, ts := newTestServer(t)

	for _, action := range []string{"refund", "close"} {
		code, m := doJSON(t, ts, http.MethodPost, "/api/pay?action="+action,
			map[string]any{"out_trade_no": "GM-X"})
		if code != http.StatusForbidden || m["error"] != "ADMIN_TOKEN_REQUIRED" {
			t.Fatalf("%s 未配令牌应 403，实际 %d %v", action, code, m)
		}
	}

	// 配了令牌但带错：仍然 403
	t.Setenv("ALIPAY_ADMIN_TOKEN", "admin-secret")
	_, ts2 := newTestServer(t)
	code, m := doJSONFrom(t, ts2, http.MethodPost, "/api/pay?action=refund", "",
		map[string]string{"x-admin-token": "wrong"}, map[string]any{"out_trade_no": "GM-X"})
	if code != http.StatusForbidden {
		t.Fatalf("错令牌应 403，实际 %d %v", code, m)
	}
}

// 回归：支付未配置时，所有支付动作统一 503（前端据此隐藏支付 UI）。
func TestPayUnconfiguredReturns503(t *testing.T) {
	_, ts := newTestServer(t)
	wallet := "0x" + strings.Repeat("ab", 20)
	for _, path := range []string{
		"/api/pay?action=create",
		"/api/pay?action=orders&wallet_address=" + wallet,
		"/api/pay?action=balance&wallet_address=" + wallet,
		"/api/pay?action=refund",
		"/api/pay?action=close",
	} {
		code, m := doJSON(t, ts, http.MethodPost, path, map[string]any{"sku": "practice_5"})
		if code != http.StatusServiceUnavailable || m["error"] != "ALIPAY_NOT_CONFIGURED" {
			t.Fatalf("%s 未配置应 503，实际 %d %v", path, code, m)
		}
	}
}

// 回归：订单列表与余额都必须校验钱包地址格式（否则会拿任意字符串查库）。
func TestPayWalletValidation(t *testing.T) {
	privPEM, pubB64 := testKeys(t)
	t.Setenv("ALIPAY_APP_ID", "2021000000000001")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	_, ts := newTestServer(t)
	for _, action := range []string{"orders", "balance"} {
		for _, bad := range []string{"", "0x123", "not-a-wallet", "0x" + strings.Repeat("z", 40)} {
			code, _ := doJSON(t, ts, http.MethodGet, "/api/pay?action="+action+"&wallet_address="+bad, nil)
			if code != http.StatusBadRequest {
				t.Fatalf("%s wallet=%q 应 400，实际 %d", action, bad, code)
			}
		}
	}

	// 合法地址：余额从 0 起
	wallet := "0x" + strings.Repeat("ab", 20)
	code, m := doJSON(t, ts, http.MethodGet, "/api/pay?action=balance&wallet_address="+wallet, nil)
	if code != http.StatusOK {
		t.Fatalf("合法钱包应 200，实际 %d %v", code, m)
	}
	if m["balance"] != float64(0) {
		t.Fatalf("新钱包余额应为 0，实际 %v", m["balance"])
	}
	if m["wallet_address"] != wallet {
		t.Fatalf("钱包地址应回显小写形式，实际 %v", m["wallet_address"])
	}
}

// 回归：订单列表的 limit 必须被钳制（防止一次拉全表）。
func TestPayOrdersLimitClamped(t *testing.T) {
	privPEM, pubB64 := testKeys(t)
	t.Setenv("ALIPAY_APP_ID", "2021000000000001")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	_, ts := newTestServer(t)
	wallet := "0x" + strings.Repeat("cd", 20)
	for _, limit := range []string{"0", "-5", "100000", "abc"} {
		code, m := doJSON(t, ts, http.MethodGet,
			"/api/pay?action=orders&wallet_address="+wallet+"&limit="+limit, nil)
		if code != http.StatusOK {
			t.Fatalf("limit=%q 应 200（钳制而非报错），实际 %d %v", limit, code, m)
		}
		if _, ok := m["orders"].([]any); !ok {
			t.Fatalf("limit=%q 应回数组，实际 %T", limit, m["orders"])
		}
	}
}

// 回归：未知会话的详情/报告/分析必须 404，不能 500 或空 200。
func TestUnknownSessionRoutes(t *testing.T) {
	_, ts := newTestServer(t)
	const missing = "999999999"
	for _, path := range []string{
		"/api/sessions/" + missing,
		"/api/sessions/" + missing + "/report",
	} {
		code, _ := doJSON(t, ts, http.MethodGet, path, nil)
		if code != http.StatusNotFound {
			t.Fatalf("%s 应 404，实际 %d", path, code)
		}
	}
	code, _ := doJSON(t, ts, http.MethodPost, "/api/sessions/"+missing+"/analyze", map[string]any{})
	if code != http.StatusNotFound {
		t.Fatalf("未知会话 analyze 应 404，实际 %d", code)
	}
}

// 回归：方法不允许必须 405（前端靠状态码区分「路径错」与「方法错」）。
func TestMethodNotAllowed(t *testing.T) {
	_, ts := newTestServer(t)
	cases := []struct{ method, path string }{
		{http.MethodPut, "/api/pay?action=catalog"},
		{http.MethodPatch, "/api/settings"},
		{http.MethodPost, "/api/avatars"},
	}
	for _, c := range cases {
		code, _ := doJSON(t, ts, c.method, c.path, nil)
		if code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s 应 405，实际 %d", c.method, c.path, code)
		}
	}
}

// 回归：转写/事件/反馈的入参校验（缺 session_id 必须 400，不能写进库里）。
func TestWriteEndpointValidation(t *testing.T) {
	_, ts := newTestServer(t)
	cases := []struct {
		path string
		body map[string]any
	}{
		{"/api/message", map[string]any{"message": "没有 session_id"}},
		{"/api/events", map[string]any{"events": []any{}}},
		{"/api/feedback", map[string]any{"overall_score": 80}},
	}
	for _, c := range cases {
		code, m := doJSON(t, ts, http.MethodPost, c.path, c.body)
		if code != http.StatusBadRequest {
			t.Fatalf("%s 缺 session_id 应 400，实际 %d %v", c.path, code, m)
		}
	}
}

// 回归：无条件会话列表必须 400（隐私门禁：不允许枚举全站会话）。
func TestSessionListRequiresFilter(t *testing.T) {
	_, ts := newTestServer(t)
	code, m := doJSON(t, ts, http.MethodGet, "/api/session", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("无条件列表应 400，实际 %d %v", code, m)
	}
}

// 回归：/api/llm 的 action 白名单（未知 action 必须 400，不能落到默认分支）。
func TestLLMActionWhitelist(t *testing.T) {
	_, ts := newTestServer(t)
	for _, action := range []string{"", "bogus", "TOPIC", "../etc/passwd"} {
		code, m := doJSON(t, ts, http.MethodPost, "/api/llm", map[string]any{"action": action})
		if code != http.StatusBadRequest {
			t.Fatalf("action=%q 应 400，实际 %d %v", action, code, m)
		}
	}
}
