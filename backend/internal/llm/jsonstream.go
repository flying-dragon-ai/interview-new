package llm

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// SafeJSONParse 对齐 TS safeJsonParse：先整体解析，失败则截取第一个 { 到最后一个 }。
func SafeJSONParse(text string, out any) bool {
	if json.Unmarshal([]byte(text), out) == nil {
		return true
	}
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start >= 0 && end > start {
		return json.Unmarshal([]byte(text[start:end+1]), out) == nil
	}
	return false
}

// parseJSONStringAt 解析 text[start] 开始的 JSON 字符串字面量。
// 返回解析值、结束位置、是否未闭合（partial）。start 处必须是 '"'。
func parseJSONStringAt(text string, start int) (value string, end int, partial bool, ok bool) {
	if start >= len(text) || text[start] != '"' {
		return "", 0, false, false
	}
	var out strings.Builder
	var pendingSurrogate rune
	i := start + 1
	flushSurrogate := func() {
		if pendingSurrogate != 0 {
			out.WriteRune(utf8.RuneError)
			pendingSurrogate = 0
		}
	}
	writeUnit := func(u rune) {
		if pendingSurrogate != 0 {
			if u >= 0xDC00 && u <= 0xDFFF {
				out.WriteRune(utf16.DecodeRune(pendingSurrogate, u))
				pendingSurrogate = 0
				return
			}
			flushSurrogate()
		}
		if u >= 0xD800 && u <= 0xDBFF {
			pendingSurrogate = u
			return
		}
		out.WriteRune(u)
	}
	for i < len(text) {
		ch := text[i]
		if ch == '\\' {
			if i+1 >= len(text) {
				return "", 0, false, false // 转义序列不完整
			}
			next := text[i+1]
			switch next {
			case 'n':
				flushSurrogate()
				out.WriteByte('\n')
			case 't':
				flushSurrogate()
				out.WriteByte('\t')
			case 'r':
				flushSurrogate()
				out.WriteByte('\r')
			case '"':
				flushSurrogate()
				out.WriteByte('"')
			case '\\':
				flushSurrogate()
				out.WriteByte('\\')
			case '/':
				flushSurrogate()
				out.WriteByte('/')
			case 'b':
				flushSurrogate()
				out.WriteByte('\b')
			case 'f':
				flushSurrogate()
				out.WriteByte('\f')
			case 'u':
				if i+6 > len(text) {
					return "", 0, false, false
				}
				var u rune
				for _, c := range text[i+2 : i+6] {
					u <<= 4
					switch {
					case c >= '0' && c <= '9':
						u |= rune(c - '0')
					case c >= 'a' && c <= 'f':
						u |= rune(c-'a') + 10
					case c >= 'A' && c <= 'F':
						u |= rune(c-'A') + 10
					default:
						flushSurrogate()
						out.WriteRune(utf8.RuneError)
						u = -1
					}
					if u < 0 {
						break
					}
				}
				if u >= 0 {
					writeUnit(u)
				}
				i += 4
			default:
				flushSurrogate()
				out.WriteByte(next)
			}
			i += 2
			continue
		}
		if ch == '"' {
			flushSurrogate()
			return out.String(), i + 1, false, true
		}
		// 普通字符按 rune 透传（多字节 UTF-8 原样保留）。
		r, size := utf8.DecodeRuneInString(text[i:])
		flushSurrogate()
		out.WriteRune(r)
		i += size
	}
	flushSurrogate()
	return out.String(), len(text), true, true
}

func skipJSONWhitespace(text string, start int) int {
	i := start
	for i < len(text) && (text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
		i++
	}
	return i
}

// StringFieldReader 是增量式 JSON 字符串字段读取器（reply 流式透传用）。
type StringFieldReader struct {
	keyRe      *regexp.Regexp
	fieldLen   int
	acc        strings.Builder
	searchFrom int
	keyEnd     int
	sentLen    int
	valueDone  bool
}

func NewStringFieldReader(field string) *StringFieldReader {
	return &StringFieldReader{
		keyRe:      regexp.MustCompile(`"` + regexp.QuoteMeta(field) + `"\s*:\s*`),
		fieldLen:   len(field),
		searchFrom: 0,
		keyEnd:     -1,
	}
}

func (r *StringFieldReader) parseCurrent() (value string, partial bool, ok bool) {
	acc := r.acc.String()
	v, _, p, ok := parseJSONStringAt(acc, skipJSONWhitespace(acc, r.keyEnd))
	return v, p, ok
}

// Push 追加流片段；返回新暴露的增量（key 未出现返回 ""，与 TS null 分支等价处理）。
func (r *StringFieldReader) Push(chunk string) (delta string, found bool) {
	if r.valueDone {
		return "", true
	}
	r.acc.WriteString(chunk)
	acc := r.acc.String()
	if r.keyEnd < 0 {
		loc := r.keyRe.FindStringIndex(acc[r.searchFrom:])
		if loc == nil {
			back := r.fieldLen + 16
			if acc := len(acc); acc > back {
				r.searchFrom = acc - back
			} else {
				r.searchFrom = 0
			}
			return "", false
		}
		r.keyEnd = r.searchFrom + loc[1]
	}
	cur, partial, ok := r.parseCurrent()
	if !ok {
		return "", true
	}
	if len(cur) > r.sentLen {
		delta = cur[r.sentLen:]
	}
	r.sentLen = len(cur)
	if !partial {
		r.valueDone = true
	}
	return delta, true
}

// FlushTail 流结束补发剩余未发送的值。
func (r *StringFieldReader) FlushTail() string {
	if r.keyEnd < 0 || r.valueDone {
		return ""
	}
	cur, _, ok := r.parseCurrent()
	if !ok {
		return ""
	}
	tail := ""
	if len(cur) > r.sentLen {
		tail = cur[r.sentLen:]
	}
	r.sentLen = len(cur)
	return tail
}

// ReplyContentSplitter 边收边判断：JSON 只透传 content 字段，纯文本整段转发。
type ReplyContentSplitter struct {
	mode   string // detect | json | raw
	rawAcc strings.Builder
	reader *StringFieldReader
}

func NewReplyContentSplitter() *ReplyContentSplitter {
	return &ReplyContentSplitter{mode: "detect", reader: NewStringFieldReader("content")}
}

// Push 返回本次应转发给客户端的增量（"" 表示暂不转发）。
func (s *ReplyContentSplitter) Push(chunk string) string {
	switch s.mode {
	case "raw":
		return chunk
	case "json":
		delta, _ := s.reader.Push(chunk)
		return delta
	default:
		s.rawAcc.WriteString(chunk)
		acc := s.rawAcc.String()
		trimmed := strings.TrimLeft(acc, " \t\n\r\v\f")
		if trimmed == "" {
			return ""
		}
		if strings.HasPrefix(trimmed, "{") {
			s.mode = "json"
			delta, _ := s.reader.Push(acc)
			return delta
		}
		s.mode = "raw"
		return acc
	}
}

// FlushTail 流结束补齐。
func (s *ReplyContentSplitter) FlushTail() string { return s.reader.FlushTail() }
