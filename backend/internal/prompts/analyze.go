package prompts

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// AnalyzePromptInput supplies a transcript and already computed metrics.
// Metrics values are strings or numbers, as in the TypeScript record.
type AnalyzePromptInput struct {
	Format     string         `json:"format"`
	JobTitle   string         `json:"jobTitle"`
	Company    string         `json:"company"`
	Topic      string         `json:"topic,omitempty"`
	Transcript string         `json:"transcript"`
	Metrics    map[string]any `json:"metrics"`

	metricOrder []string
}

// UnmarshalJSON records the property order of metrics for Object.entries parity.
func (in *AnalyzePromptInput) UnmarshalJSON(data []byte) error {
	type fields AnalyzePromptInput
	wire := struct {
		*fields
		Metrics json.RawMessage `json:"metrics"`
	}{fields: (*fields)(in)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.Metrics == nil {
		return nil
	}
	if bytes.Equal(wire.Metrics, []byte("null")) {
		in.Metrics, in.metricOrder = nil, nil
		return nil
	}

	dec := json.NewDecoder(bytes.NewReader(wire.Metrics))
	dec.UseNumber()
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("metrics must be a JSON object")
	}
	metrics := make(map[string]any)
	var order []string
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		name := key.(string) // Object member names are strings.
		var value any
		if err := dec.Decode(&value); err != nil {
			return err
		}
		if _, exists := metrics[name]; !exists {
			order = append(order, name)
		}
		metrics[name] = value
	}
	in.Metrics, in.metricOrder = metrics, order
	return nil
}

func jsObjectIndex(key string) (uint64, bool) {
	n, err := strconv.ParseUint(key, 10, 32)
	return n, err == nil && n < 1<<32-1 && strconv.FormatUint(n, 10) == key
}

func (in AnalyzePromptInput) metricLines() string {
	// Array index keys come first, numerically; other JSON keys keep insertion
	// order. A Go map alone has no insertion order, so use a stable fallback.
	order := make(map[string]int, len(in.metricOrder))
	for i, key := range in.metricOrder {
		order[key] = i + 1
	}
	keys := slices.Collect(maps.Keys(in.Metrics))
	slices.SortFunc(keys, func(a, b string) int {
		ai, aIndex := jsObjectIndex(a)
		bi, bIndex := jsObjectIndex(b)
		switch {
		case aIndex && bIndex:
			return cmp.Compare(ai, bi)
		case aIndex:
			return -1
		case bIndex:
			return 1
		}
		aOrder, bOrder := order[a], order[b]
		if aOrder == 0 && bOrder == 0 {
			return cmp.Compare(a, b)
		}
		if aOrder == 0 {
			return 1
		}
		if bOrder == 0 {
			return -1
		}
		return cmp.Compare(aOrder, bOrder)
	})

	lines := make([]string, len(keys))
	for i, key := range keys {
		lines[i] = "- " + key + ": " + metricString(in.Metrics[key])
	}
	return strings.Join(lines, "\n")
}

func metricString(value any) string {
	if n, ok := value.(json.Number); ok {
		f, _ := n.Float64() // Range overflow is Infinity, as in JS.
		return jsNumber(f)
	}
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Float32, reflect.Float64:
		return jsNumber(v.Float())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return jsNumber(float64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return jsNumber(float64(v.Uint()))
	case reflect.Invalid:
		return "null"
	default:
		return fmt.Sprint(value)
	}
}

// BuildAnalyzePrompt asks for the semantic subscores and quoted evidence.
func BuildAnalyzePrompt(in AnalyzePromptInput) string {
	format := `无领导小组讨论`
	dims := []string{"content", "teamwork", "structure", "leadership", "stress", "communication"}
	if in.Format == "panel" {
		format = `结构化单面`
		dims = []string{"jobFit", "analysis", "star", "growth", "motivation", "resilience", "questions"}
	}
	topic := ""
	if in.Topic != "" {
		topic = `题目：` + in.Topic
	}
	scores := make([]string, len(dims))
	for i, dim := range dims {
		scores[i] = `"` + dim + `":0`
	}
	return fmt.Sprintf(`你在为一场【%s】岗位的%s做面后语义分析。
公司：%s
%s

规则引擎实算指标：
%s

转写文本：
%s

请为以下维度各打一个 0-100 的子分，并给出证据引用（原话 + 时间戳）：
%s

只输出一行 JSON：{"scores":{%s},"evidence":[{"dimension":"%s","timestamp_ms":0,"content":"原话"}],"suggestions":["改进建议"]}`,
		in.JobTitle, format, in.Company, topic, in.metricLines(), in.Transcript, strings.Join(dims, `、`), strings.Join(scores, ","), dims[0])
}
