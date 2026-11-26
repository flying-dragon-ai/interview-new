package llm

import (
	"strings"
	"testing"
)

// 回归：手写 JSON 字符串扫描器的边界 —— 转义、代理对、未闭合、非法起始。
// 这段代码在流式增量解析的热路径上，错一个字节就会把模型输出切坏。
func TestParseJSONStringAt(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		start   int
		want    string
		wantEnd int
		partial bool
		ok      bool
	}{
		{
			name: "简单字符串", text: `"hello"`, start: 0,
			want: "hello", wantEnd: 7, ok: true,
		},
		{
			name: "带尾随内容", text: `"hi", "next"`, start: 0,
			want: "hi", wantEnd: 4, ok: true,
		},
		{
			name: "转义引号", text: `"a\"b"`, start: 0,
			want: `a"b`, wantEnd: 6, ok: true,
		},
		{
			name: "转义反斜杠", text: `"a\\b"`, start: 0,
			want: `a\b`, wantEnd: 6, ok: true,
		},
		{
			name: "换行与制表", text: `"a\nb\tc"`, start: 0,
			want: "a\nb\tc", wantEnd: 9, ok: true,
		},
		{
			name: "unicode 转义", text: `"\u4f60\u597d"`, start: 0,
			want: "你好", wantEnd: 14, ok: true,
		},
		{
			name: "代理对（emoji）", text: `"\ud83d\ude00"`, start: 0,
			want: "😀", wantEnd: 14, ok: true,
		},
		{
			name: "孤立高位代理", text: `"\ud83d"`, start: 0,
			want: "\uFFFD", wantEnd: 8, ok: true,
		},
		{
			// 未闭合但可解析：返回已读到的内容 + partial=true，调用方继续累积。
			name: "未闭合", text: `"abc`, start: 0,
			want: "abc", wantEnd: 4, partial: true, ok: true,
		},
		{
			// 尾部反斜杠：转义序列不完整，无法确定下一个字符，回 ok=false 让调用方等下一块。
			name: "未闭合且以反斜杠结尾", text: `"abc\`, start: 0,
			want: "", wantEnd: 0, partial: false, ok: false,
		},
		{
			name: "起始不是引号", text: `abc"`, start: 0,
			want: "", wantEnd: 0, ok: false,
		},
		{
			name: "start 越界", text: `"a"`, start: 99,
			want: "", wantEnd: 0, ok: false,
		},
		{
			name: "从中间开始", text: `xx"mid"yy`, start: 2,
			want: "mid", wantEnd: 7, ok: true,
		},
		{
			name: "空字符串", text: `""`, start: 0,
			want: "", wantEnd: 2, ok: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, end, partial, ok := parseJSONStringAt(c.text, c.start)
			if ok != c.ok {
				t.Fatalf("ok = %v want %v", ok, c.ok)
			}
			if partial != c.partial {
				t.Fatalf("partial = %v want %v", partial, c.partial)
			}
			if !c.ok {
				return
			}
			if got != c.want {
				t.Fatalf("value = %q want %q", got, c.want)
			}
			if end != c.wantEnd {
				t.Fatalf("end = %d want %d", end, c.wantEnd)
			}
		})
	}
}

// 回归：增量喂入时，未闭合的字符串必须报 partial 而不是当成解析失败，
// 否则流式解析会在每个 chunk 边界丢内容。
func TestParseJSONStringAtIncremental(t *testing.T) {
	full := `"这是一个比较长的中文回答，用来验证分块解析"`
	for cut := 1; cut < len(full); cut++ {
		prefix := full[:cut]
		_, _, partial, ok := parseJSONStringAt(prefix, 0)
		if !ok {
			// 唯一允许的 ok=false：前缀以反斜杠结尾（转义序列不完整）。
			if !strings.HasSuffix(prefix, `\`) {
				t.Fatalf("cut=%d 不该 ok=false: %q", cut, prefix)
			}
			continue
		}
		if !partial {
			t.Fatalf("cut=%d 未闭合应报 partial=true: %q", cut, prefix)
		}
	}
	// 完整串必须成功、非 partial、内容一致。
	got, end, partial, ok := parseJSONStringAt(full, 0)
	if !ok || partial {
		t.Fatalf("完整串应 ok=true partial=false，实际 ok=%v partial=%v", ok, partial)
	}
	if got != strings.Trim(full, `"`) {
		t.Fatalf("内容不符: %q", got)
	}
	if end != len(full) {
		t.Fatalf("end = %d want %d", end, len(full))
	}
}

// 回归：SafeJSONParse 必须容忍模型在 JSON 前后加废话（```json 围栏、解释文字）。
func TestSafeJSONParseToleratesNoise(t *testing.T) {
	type payload struct {
		Content string `json:"content"`
	}
	cases := []string{
		`{"content":"ok"}`,
		"```json\n{\"content\":\"ok\"}\n```",
		`好的，这是结果：{"content":"ok"} 希望有帮助`,
		"  \n{\"content\":\"ok\"}\n  ",
	}
	for _, raw := range cases {
		var p payload
		if !SafeJSONParse(raw, &p) {
			t.Fatalf("应解析成功: %q", raw)
		}
		if p.Content != "ok" {
			t.Fatalf("内容不符: %q → %q", raw, p.Content)
		}
	}

	var p payload
	if SafeJSONParse("完全不是 JSON", &p) {
		t.Fatal("纯文本不该被当成 JSON")
	}
	if SafeJSONParse("", &p) {
		t.Fatal("空串不该被当成 JSON")
	}
}
