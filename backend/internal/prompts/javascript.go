package prompts

import (
	"math"
	"strconv"
	"strings"
)

// jsReplaceFirst matches String.replace with a string pattern and replacement.
// In particular, the caller's text may contain JS replacement tokens.
func jsReplaceFirst(s, old, replacement string) string {
	i := strings.Index(s, old)
	if i == -1 {
		return s
	}
	before, after := s[:i], s[i+len(old):]
	if !strings.Contains(replacement, "$") {
		return before + replacement + after
	}
	var out strings.Builder
	out.WriteString(before)
	for len(replacement) != 0 {
		j := strings.IndexByte(replacement, '$')
		if j == -1 || j == len(replacement)-1 {
			out.WriteString(replacement)
			break
		}
		out.WriteString(replacement[:j])
		replacement = replacement[j+1:]
		switch replacement[0] {
		case '$':
			out.WriteByte('$')
		case '&':
			out.WriteString(old)
		case '`':
			out.WriteString(before)
		case '\'':
			out.WriteString(after)
		default:
			out.WriteByte('$')
			continue
		}
		replacement = replacement[1:]
	}
	out.WriteString(after)
	return out.String()
}

// jsNumber implements the Number-to-string formatting used by interpolation.
func jsNumber(n float64) string {
	switch {
	case n == 0:
		return "0"
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case math.Abs(n) >= 1e-6 && math.Abs(n) < 1e21:
		return strconv.FormatFloat(n, 'f', -1, 64)
	default:
		s := strconv.FormatFloat(n, 'e', -1, 64)
		if e := strings.IndexByte(s, 'e'); e >= 0 && s[e+2] == '0' {
			return s[:e+2] + s[e+3:]
		}
		return s
	}
}

// jsLength counts UTF-16 code units, as String.length does.
func jsLength(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}
