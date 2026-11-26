package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 回归：令牌比较必须常数时间且长度不等直接 false（不能靠 == 泄露前缀）。
func TestTokenEquals(t *testing.T) {
	if !TokenEquals("abc123", "abc123") {
		t.Fatal("相同令牌应通过")
	}
	if TokenEquals("abc123", "abc124") {
		t.Fatal("不同令牌应拒绝")
	}
	if TokenEquals("abc", "abc123") {
		t.Fatal("长度不等应拒绝")
	}
	if TokenEquals("", "") {
		// 空 vs 空：长度相等且内容相等，返回 true。
		// 调用方必须先判空（handler 里 expected == "" 时直接 403），这里只锁定行为。
		t.Log("空令牌比较返回 true —— 调用方必须先判空")
	}
	if TokenEquals("", "x") {
		t.Fatal("空 vs 非空应拒绝")
	}
}

// 回归：设置页写保护依赖内网判定，公网地址必须判为 false。
func TestIsPrivateAddress(t *testing.T) {
	private := []string{
		"127.0.0.1", "::1", "localhost",
		"10.0.0.5", "172.16.3.4", "172.31.255.254", "192.168.1.1",
		"169.254.1.1", "::ffff:127.0.0.1", "::ffff:192.168.0.1",
	}
	for _, ip := range private {
		if !IsPrivateAddress(ip) {
			t.Fatalf("%q 应判为内网", ip)
		}
	}
	public := []string{
		"8.8.8.8", "1.1.1.1", "172.32.0.1", "172.15.255.255",
		"203.0.113.9", "2001:4860:4860::8888", "", "not-an-ip",
	}
	for _, ip := range public {
		if IsPrivateAddress(ip) {
			t.Fatalf("%q 应判为公网", ip)
		}
	}
}

// 回归：ClientIP 取 X-Forwarded-For 首段（Caddy 反代后 RemoteAddr 恒为 127.0.0.1）。
func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1, 10.0.0.2")
	if got := ClientIP(r); got != "203.0.113.7" {
		t.Fatalf("应取首段，得到 %q", got)
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "  198.51.100.4  ")
	if got := ClientIP(r); got != "198.51.100.4" {
		t.Fatalf("应去空白，得到 %q", got)
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "192.0.2.10:54321"
	if got := ClientIP(r); got != "192.0.2.10" {
		t.Fatalf("无 XFF 时应回落 RemoteAddr，得到 %q", got)
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "malformed"
	if got := ClientIP(r); got != "malformed" {
		t.Fatalf("无法拆分时应原样返回，得到 %q", got)
	}
}

// 回归：JSON / Err 的 Content-Type 与响应体形状是前端契约的一部分。
func TestJSONAndErr(t *testing.T) {
	w := httptest.NewRecorder()
	JSON(w, 201, map[string]any{"ok": true})
	if w.Code != 201 {
		t.Fatalf("状态码应为 201，实际 %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type 不符: %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("响应体不符: %v", body)
	}

	w = httptest.NewRecorder()
	Err(w, 400, "参数错误")
	if w.Code != 400 {
		t.Fatalf("状态码应为 400，实际 %d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "参数错误" {
		t.Fatalf("错误体应为 {error: msg}，实际 %v", body)
	}
}

// 回归：SSE 帧格式必须是 "event: X\ndata: {...}\n\n"，且写完即 flush。
func TestSSEWriterFormat(t *testing.T) {
	w := httptest.NewRecorder()
	sse := NewSSEWriter(w)

	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type 不符: %q", ct)
	}
	if w.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatal("缺 X-Accel-Buffering: no（nginx 会缓冲 SSE）")
	}
	if w.Header().Get("Cache-Control") != "no-cache, no-transform" {
		t.Fatalf("Cache-Control 不符: %q", w.Header().Get("Cache-Control"))
	}

	sse.Send("delta", map[string]any{"delta": "你好"})
	got := w.Body.String()
	if !strings.HasPrefix(got, "event: delta\ndata: ") {
		t.Fatalf("SSE 帧头不符: %q", got)
	}
	if !strings.HasSuffix(got, "\n\n") {
		t.Fatalf("SSE 帧必须以空行结尾: %q", got)
	}
	if !strings.Contains(got, `"delta":"你好"`) {
		t.Fatalf("SSE data 未正确序列化: %q", got)
	}
	if !w.Flushed {
		t.Fatal("Send 后必须 flush（否则流式退化成一次性缓冲）")
	}
}

// 回归：Close 之后不能再写（客户端已断开时避免往死连接写）。
func TestSSEWriterCloseStopsWrites(t *testing.T) {
	w := httptest.NewRecorder()
	sse := NewSSEWriter(w)
	sse.Send("a", map[string]any{"n": 1})
	before := w.Body.Len()

	sse.Close()
	if !sse.Closed() {
		t.Fatal("Close 后 Closed() 应为 true")
	}
	sse.Send("b", map[string]any{"n": 2})
	if w.Body.Len() != before {
		t.Fatal("Close 后不该再写入")
	}
}

// 回归：不可序列化的值不能让 Send panic（SSE 循环里 panic 会带走整个请求）。
func TestSSEWriterSkipsUnmarshalable(t *testing.T) {
	w := httptest.NewRecorder()
	sse := NewSSEWriter(w)
	sse.Send("bad", map[string]any{"ch": make(chan int)})
	if w.Body.Len() != 0 {
		t.Fatalf("不可序列化的值应被跳过，实际写入 %q", w.Body.String())
	}
	if sse.Closed() {
		t.Fatal("序列化失败不该关闭流")
	}
}

// 回归：请求体解析容错（空体/非法 JSON/非对象都回空 map，不报错）。
func TestReadBodyJSON(t *testing.T) {
	cases := []struct {
		name string
		body string
		want map[string]any
	}{
		{"对象", `{"a":1,"b":"x"}`, map[string]any{"a": float64(1), "b": "x"}},
		{"空体", ``, map[string]any{}},
		{"非法 JSON", `{not json`, map[string]any{}},
		{"数组", `[1,2,3]`, map[string]any{}},
		{"字符串", `"hello"`, map[string]any{}},
		{"null", `null`, map[string]any{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
			got := ReadBodyJSON(r)
			if got == nil {
				t.Fatal("必须返回非 nil map")
			}
			if len(got) != len(c.want) {
				t.Fatalf("字段数不符: %v want %v", got, c.want)
			}
			for k, v := range c.want {
				if got[k] != v {
					t.Fatalf("字段 %q = %v want %v", k, got[k], v)
				}
			}
		})
	}
}

// 回归：请求体上限 32MB，超限必须解析失败而不是吃满内存。
func TestReadBodyJSONSizeLimit(t *testing.T) {
	// 构造一个略超 32MB 的对象体。
	huge := `{"k":"` + strings.Repeat("a", 33<<20) + `"}`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(huge))
	got := ReadBodyJSON(r)
	if len(got) != 0 {
		t.Fatalf("超限请求体应解析失败，实际拿到 %d 个字段", len(got))
	}
}
