package httpapi

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

// keysOf 返回 map 的键集合（已排序），用于逐字比对响应形状。
func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func assertKeys(t *testing.T, label string, got map[string]any, want ...string) {
	t.Helper()
	g := keysOf(got)
	w := append([]string(nil), want...)
	sort.Strings(w)
	if len(g) != len(w) {
		t.Fatalf("%s 键集合不符\n got: %v\nwant: %v", label, g, w)
	}
	for i := range w {
		if g[i] != w[i] {
			t.Fatalf("%s 键集合不符\n got: %v\nwant: %v", label, g, w)
		}
	}
}

// 回归：会话行的 JSON 形状就是前端契约。多一个字段前端会忽略，
// 少一个字段前端拿到 undefined —— 所以这里逐字锁定。
func TestContractSessionRow(t *testing.T) {
	_, ts := newTestServer(t)
	wallet := "0x" + strings.Repeat("ab", 20)

	code, session := doJSON(t, ts, http.MethodPost, "/api/session", map[string]any{
		"company": "契约公司", "job_title": "后端工程师", "topic": "契约题目",
		"wallet_address": wallet, "voice_enabled": true, "roles": []any{},
	})
	if code != http.StatusOK {
		t.Fatalf("创建会话 = %d %v", code, session)
	}
	assertKeys(t, "POST /api/session", session,
		"id", "company", "job_title", "topic", "topic_type", "roles",
		"voice_enabled", "camera_enabled", "status", "user_id", "wallet_address",
		"format", "started_at", "ended_at", "created_at",
	)

	// 列表元素形状必须与单条一致。
	code, list := doList(t, ts, "/api/session?wallet_address="+wallet)
	if code != http.StatusOK || len(list) != 1 {
		t.Fatalf("列表 = %d %v", code, list)
	}
	row, ok := list[0].(map[string]any)
	if !ok {
		t.Fatalf("列表元素应为对象，实际 %T", list[0])
	}
	assertKeys(t, "GET /api/session[]", row,
		"id", "company", "job_title", "topic", "topic_type", "roles",
		"voice_enabled", "camera_enabled", "status", "user_id", "wallet_address",
		"format", "started_at", "ended_at", "created_at",
	)
}

// 回归：报告行的 JSON 形状（前端 reportEngine 逐字段读取）。
func TestContractReportRow(t *testing.T) {
	_, ts := newTestServer(t)
	wallet := "0x" + strings.Repeat("cd", 20)
	_, session := doJSON(t, ts, http.MethodPost, "/api/session", map[string]any{
		"company": "c", "job_title": "j", "topic": "t", "wallet_address": wallet,
	})
	sid := int64(session["id"].(float64))

	code, _ := doJSON(t, ts, http.MethodPost, "/api/feedback", map[string]any{
		"session_id": sid, "overall_score": 85,
		"dimension_scores": map[string]any{"content": 80},
		"suggestions":      []string{"多说数据"},
	})
	if code != http.StatusOK {
		t.Fatalf("写报告 = %d", code)
	}

	code, report := doJSON(t, ts, http.MethodGet, "/api/sessions/"+itoa64(sid)+"/report", nil)
	if code != http.StatusOK {
		t.Fatalf("读报告 = %d %v", code, report)
	}
	assertKeys(t, "GET /api/sessions/{id}/report", report,
		"id", "session_id", "overall_score", "dimension_scores", "evidence_pool",
		"suggestions", "timing", "voice_share", "structural_contribution",
		"interruption_handling", "created_at",
	)
}

// 回归：头像目录的响应形状（前端按 presets/count/industries 三键读取）。
func TestContractAvatars(t *testing.T) {
	_, ts := newTestServer(t)
	code, m := doJSON(t, ts, http.MethodGet, "/api/avatars/presets", nil)
	if code != http.StatusOK {
		t.Fatalf("avatars = %d", code)
	}
	assertKeys(t, "GET /api/avatars/presets", m, "presets", "count", "industries")

	presets, ok := m["presets"].([]any)
	if !ok || len(presets) == 0 {
		t.Fatalf("presets 应为非空数组，实际 %T", m["presets"])
	}
	first, ok := presets[0].(map[string]any)
	if !ok {
		t.Fatalf("preset 元素应为对象，实际 %T", presets[0])
	}
	assertKeys(t, "presets[0]", first,
		"id", "name", "industry", "type", "asset_url", "viseme_asset_url",
		"emotion_asset_url", "default_voice_id", "tags",
	)
}

// 回归：支付目录的响应形状（未配置时也必须回这三个键，前端据此判断是否渲染支付）。
func TestContractPayCatalog(t *testing.T) {
	_, ts := newTestServer(t)
	code, m := doJSON(t, ts, http.MethodGet, "/api/pay?action=catalog", nil)
	if code != http.StatusOK {
		t.Fatalf("catalog = %d", code)
	}
	assertKeys(t, "GET /api/pay?action=catalog", m, "alipay", "database", "skus")

	alipay, ok := m["alipay"].(map[string]any)
	if !ok {
		t.Fatalf("alipay 应为对象，实际 %T", m["alipay"])
	}
	if _, present := alipay["configured"]; !present {
		t.Fatalf("alipay.configured 缺失: %v", alipay)
	}
}

// 回归：设置页的响应形状（前端按这些键渲染配置面板）。
func TestContractSettings(t *testing.T) {
	_, ts := newTestServer(t)
	code, m := doJSONFrom(t, ts, http.MethodGet, "/api/settings", "127.0.0.1", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("settings = %d", code)
	}
	assertKeys(t, "GET /api/settings", m,
		"writable", "reason", "authorized", "authReason", "tokenRequired", "scope",
		"configFile", "groups", "database", "entries",
	)
}

// 回归：healthz 的响应形状（部署门禁与容器 healthcheck 都读它）。
func TestContractHealthz(t *testing.T) {
	_, ts := newTestServer(t)
	code, m := doJSON(t, ts, http.MethodGet, "/healthz", nil)
	if code != http.StatusOK {
		t.Fatalf("healthz = %d", code)
	}
	assertKeys(t, "GET /healthz", m,
		"ok", "db", "db_ok", "db_latency_ms", "realtime_active",
		"writer_committed", "writer_batches", "writer_dropped", "writer_pending",
	)
}

// 回归：错误响应统一是 {"error": ...}，前端靠这个键判断失败。
func TestContractErrorShape(t *testing.T) {
	_, ts := newTestServer(t)
	cases := []struct{ method, path string }{
		{http.MethodGet, "/api/session"},            // 400 隐私门禁
		{http.MethodGet, "/api/sessions/999999999"}, // 404
		{http.MethodPost, "/api/llm"},               // 400 缺 action
		{http.MethodGet, "/api/pay?action=orders"},  // 400 缺钱包
	}
	for _, c := range cases {
		code, m := doJSON(t, ts, c.method, c.path, nil)
		if code < 400 {
			t.Fatalf("%s %s 应 >=400，实际 %d", c.method, c.path, code)
		}
		if _, present := m["error"]; !present {
			t.Fatalf("%s %s 错误响应缺 error 键: %v", c.method, c.path, m)
		}
	}
}
