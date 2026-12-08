package llm

import "strings"

const thinkOpen = "<think>"
const thinkClose = "</think>"

// asciiLower 只折叠 ASCII 字母；非 ASCII 字节原样保留。
// 不能用 strings.ToLower：它把非法 UTF-8 字节替换成 RuneError，
// 会改变字节长度，导致按 lower 算出的下标切坏原 buf 的多字节字符。
func asciiLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// indexTag 大小写不敏感地查找 ASCII 标签，返回原 buf 的字节下标。
func indexTag(buf, tag string) int {
	n, m := len(buf), len(tag)
	for i := 0; i+m <= n; i++ {
		j := 0
		for j < m && asciiLower(buf[i+j]) == tag[j] {
			j++
		}
		if j == m {
			return i
		}
	}
	return -1
}

// hasTagPrefixSuffix 报告 buf 是否以 tag[:n] 结尾（大小写不敏感）。
func hasTagPrefixSuffix(buf, tag string, n int) bool {
	if len(buf) < n {
		return false
	}
	tail := buf[len(buf)-n:]
	for i := 0; i < n; i++ {
		if asciiLower(tail[i]) != tag[i] {
			return false
		}
	}
	return true
}

// partialTagTail 返回 buf 末尾是 tag 前缀的最长后缀长度（大小写不敏感）。
func partialTagTail(buf, tag string) int {
	max := len(tag) - 1
	if len(buf) < max {
		max = len(buf)
	}
	for n := max; n > 0; n-- {
		if hasTagPrefixSuffix(buf, tag, n) {
			return n
		}
	}
	return 0
}

// StripThinkBlocks 一次性过滤：去掉所有 <think>…</think>；未闭合尾部整段丢弃。
func StripThinkBlocks(text string) string {
	if text == "" {
		return ""
	}
	var out strings.Builder
	rest := text
	for {
		start := indexTag(rest, thinkOpen)
		if start < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:start])
		end := indexTag(rest[start+len(thinkOpen):], thinkClose)
		if end < 0 {
			break
		}
		rest = rest[start+len(thinkOpen)+end+len(thinkClose):]
	}
	return strings.TrimRight(strings.TrimLeft(out.String(), " \t\n\r\v\f"), " \t\n\r\v\f")
}

// ThinkStreamFilter 是增量过滤器：状态机 + 半个标签的扣留窗口。
type ThinkStreamFilter struct {
	buf     strings.Builder
	inThink bool
	started bool
}

func NewThinkStreamFilter() *ThinkStreamFilter { return &ThinkStreamFilter{} }

func (f *ThinkStreamFilter) emit(chunk string) string {
	if chunk == "" {
		return ""
	}
	if f.started {
		return chunk
	}
	trimmed := strings.TrimLeft(chunk, " \t\n\r\v\f")
	if trimmed == "" {
		return ""
	}
	f.started = true
	return trimmed
}

func (f *ThinkStreamFilter) drain() string {
	var out strings.Builder
	for {
		buf := f.buf.String()
		if f.inThink {
			end := indexTag(buf, thinkClose)
			if end < 0 {
				// 扣住可能是半个闭合标签的尾巴（ASCII 前缀匹配，不会切坏多字节字符）。
				keep := partialTagTail(buf, thinkClose)
				f.buf.Reset()
				if keep > 0 {
					f.buf.WriteString(buf[len(buf)-keep:])
				}
				return out.String()
			}
			f.buf.Reset()
			f.buf.WriteString(buf[end+len(thinkClose):])
			f.inThink = false
			continue
		}
		start := indexTag(buf, thinkOpen)
		if start >= 0 {
			out.WriteString(buf[:start])
			f.buf.Reset()
			f.buf.WriteString(buf[start+len(thinkOpen):])
			f.inThink = true
			continue
		}
		keep := partialTagTail(buf, thinkOpen)
		out.WriteString(buf[:len(buf)-keep])
		f.buf.Reset()
		if keep > 0 {
			f.buf.WriteString(buf[len(buf)-keep:])
		}
		return out.String()
	}
}

// Push 追加增量，返回本次可见文本。
//
// 快路径：不在思考块里、没有待拼接的半截标签、增量里也不含 '<' 时，
// 这段文本不可能开启或闭合思考块，直接透传即可。
// 这是绝大多数情况（模型输出里 '<' 极少出现），省掉一次 buffer 拷贝
// 和两次 strings.Builder 分配。一场群面 2000 个增量，摊下来是实打实的收益。
func (f *ThinkStreamFilter) Push(delta string) string {
	if delta == "" {
		return ""
	}
	if !f.inThink && f.buf.Len() == 0 && strings.IndexByte(delta, '<') < 0 {
		return f.emit(delta)
	}
	f.buf.WriteString(delta)
	return f.emit(f.drain())
}

// Flush 流结束：返回残留可见文本（未闭合思考块不会吐出）。
func (f *ThinkStreamFilter) Flush() string { return f.emit(f.drain()) }
