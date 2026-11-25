package llm

import "testing"

func TestStripThinkBlocks(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"hello", "hello"},
		{"<think>reasoning</think>answer", "answer"},
		{"a<think>x</think>b<think>y</think>c", "abc"},
		{"<THINK>x</THINK>answer", "answer"},
		{"prefix<think>unclosed tail", "prefix"},
		{"  <think>x</think>\n\n{\"content\":\"你好\"}  ", "{\"content\":\"你好\"}"},
	}
	for _, c := range cases {
		if got := StripThinkBlocks(c.in); got != c.want {
			t.Errorf("StripThinkBlocks(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// 标签被切在两个 chunk 之间：增量过滤必须扛住。
func TestThinkStreamFilterSplitTag(t *testing.T) {
	f := NewThinkStreamFilter()
	var out string
	for _, chunk := range []string{"答", "<thi", "nk>隐藏", "推理</thi", "nk>可见", "<think>未闭合"} {
		out += f.Push(chunk)
	}
	out += f.Flush()
	if out != "答可见" {
		t.Fatalf("增量过滤 = %q, want 答可见", out)
	}
}

func TestThinkStreamFilterLeadingWhitespace(t *testing.T) {
	f := NewThinkStreamFilter()
	out := f.Push("\n\n") + f.Push("  正文")
	if out != "正文" {
		t.Fatalf("首个可见字符前空白未吃掉: %q", out)
	}
}

func TestSafeJSONParse(t *testing.T) {
	var v map[string]any
	if !SafeJSONParse(`{"a":1}`, &v) || v["a"].(float64) != 1 {
		t.Fatal("整体解析失败")
	}
	v = nil
	if !SafeJSONParse("前缀 {\"a\":2} 后缀", &v) || v["a"].(float64) != 2 {
		t.Fatal("截取解析失败")
	}
	if SafeJSONParse("没有 JSON", &v) {
		t.Fatal("无 JSON 竟然成功")
	}
}

func TestStringFieldReaderIncremental(t *testing.T) {
	r := NewStringFieldReader("content")
	var got string
	chunks := []string{`{"emo`, `tion":"neutral","content":"你`, `好，世`, `界","target":"user"}`}
	for _, c := range chunks {
		d, _ := r.Push(c)
		got += d
	}
	got += r.FlushTail()
	if got != "你好，世界" {
		t.Fatalf("增量提取 = %q, want 你好，世界", got)
	}
}

func TestStringFieldReaderEscapes(t *testing.T) {
	r := NewStringFieldReader("content")
	d1, _ := r.Push(`{"content":"line1\nline2\t\"quoted\" \\ end"}`)
	if d1 != "line1\nline2\t\"quoted\" \\ end" {
		t.Fatalf("转义解析 = %q", d1)
	}
}

func TestStringFieldReaderUnicode(t *testing.T) {
	r := NewStringFieldReader("content")
	d, _ := r.Push(`{"content":"\u4f60\u597d\ud83d\ude00"}`)
	if d != "你好😀" {
		t.Fatalf("unicode 解析 = %q, want 你好😀", d)
	}
}

func TestReplyContentSplitterRawMode(t *testing.T) {
	s := NewReplyContentSplitter()
	var got string
	for _, c := range []string{"  ", "纯文本", "回复"} {
		got += s.Push(c)
	}
	if got != "  纯文本回复" {
		t.Fatalf("raw 模式 = %q", got)
	}
}

func TestReplyContentSplitterJSONMode(t *testing.T) {
	s := NewReplyContentSplitter()
	var got string
	for _, c := range []string{`{"content":"片段`, `一"}`, `尾部垃圾`} {
		got += s.Push(c)
	}
	got += s.FlushTail()
	if got != "片段一" {
		t.Fatalf("json 模式 = %q, want 片段一", got)
	}
}
