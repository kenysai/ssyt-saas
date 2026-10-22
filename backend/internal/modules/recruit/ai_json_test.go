package recruit

import (
	"reflect"
	"strings"
	"testing"
)

func TestRepairJSON(t *testing.T) {
	cases := []struct {
		name string
		in   string
		how  JSONRepair
		want map[string]any
	}{
		{"valid as it is", `{"a": 1, "b": ["x", "y"]}`, JSONClean, map[string]any{"a": 1.0, "b": []any{"x", "y"}}},
		{"leading and trailing whitespace and a BOM", "\ufeff \n{\"a\": true}\n ", JSONClean, map[string]any{"a": true}},
		{"wrapped in a code fence", "```json\n{\"a\": 1}\n```", JSONExtracted, map[string]any{"a": 1.0}},
		{"explanation before and after", "好的，结果如下：{\"a\": {\"b\": 2}} 以上。", JSONExtracted, map[string]any{"a": map[string]any{"b": 2.0}}},

		{"cut inside a string", `{"a": "hello wor`, JSONClosed, map[string]any{"a": "hello wor"}},
		{"cut inside a string with an escaped quote", `{"a": "say \"hi`, JSONClosed, map[string]any{"a": `say "hi`}},
		{"cut after a comma", `{"a": 1, "b": 2,`, JSONClosed, map[string]any{"a": 1.0, "b": 2.0}},
		{"unclosed nested object and array", `{"mandatory": {"items": [{"requirement": "本科", "met": true}, {"requirement": "5年`, JSONClosed,
			map[string]any{"mandatory": map[string]any{"items": []any{
				map[string]any{"requirement": "本科", "met": true}, map[string]any{"requirement": "5年"}}}}},
		{"cut at the end of an array element", `{"skills": [{"skill": "Go", "level": "熟悉"}, {"skill": "SQL", "level": "掌握"}`, JSONClosed,
			map[string]any{"skills": []any{map[string]any{"skill": "Go", "level": "熟悉"}, map[string]any{"skill": "SQL", "level": "掌握"}}}},
		{"truncated after a fence opener", "```json\n{\"a\": [1, 2, 3", JSONClosed, map[string]any{"a": []any{1.0, 2.0, 3.0}}},

		// past rims: the cut is in the middle of a value, so the unfinished last element is dropped
		{"cut after a key", `{"a": 1, "b"`, JSONSalvaged, map[string]any{"a": 1.0}},
		{"cut after a colon", `{"a": 1, "b":`, JSONSalvaged, map[string]any{"a": 1.0}},
		{"cut inside a number", `{"a": 1, "b": 12.`, JSONSalvaged, map[string]any{"a": 1.0}},
		{"cut inside a literal", `{"a": true, "b": tr`, JSONSalvaged, map[string]any{"a": true}},
		{"cut inside the second array element's object key", `{"items": [{"x": 1}, {"y"`, JSONSalvaged,
			map[string]any{"items": []any{map[string]any{"x": 1.0}}}},
		{"cut inside an escape", `{"a": 1, "b": "line\`, JSONClosed, nil}, // see below: either repair is acceptable
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, how := RepairJSON(c.in)
			if got == nil {
				t.Fatal("the result must never be nil")
			}
			if c.want == nil { // the "either way" case: only that something sensible came out
				if how == JSONUnusable || got["a"] != 1.0 {
					t.Errorf("got %v (%d)", got, how)
				}
				return
			}
			if how != c.how || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v (how %d), want %v (how %d)", got, how, c.want, c.how)
			}
		})
	}
}

func TestRepairJSONGivesUp(t *testing.T) {
	for _, in := range []string{"", "   ", "no json here", "[1, 2, 3]", "}{", `{"a"`, `"just a string"`, "null"} {
		got, how := RepairJSON(in)
		if got == nil {
			t.Errorf("%q: nil map", in)
		}
		if how == JSONUnusable && len(got) != 0 {
			t.Errorf("%q: unusable but not empty: %v", in, got)
		}
	}
	if got, how := RepairJSON("no json here"); how != JSONUnusable || len(got) != 0 {
		t.Errorf("no braces: %v %d", got, how)
	}
}

func TestRepairJSONBraceInsideStringsDoesNotConfuseTheScan(t *testing.T) {
	got, how := RepairJSON(`{"a": "}{][", "b": ["x"`)
	if how != JSONClosed || !reflect.DeepEqual(got, map[string]any{"a": "}{][", "b": []any{"x"}}) {
		t.Errorf("got %v (%d)", got, how)
	}
}

func TestRepairJSONOnALargeCutReply(t *testing.T) {
	// a 200 KB reply cut mid-string repairs in one pass (the scan is linear, not quadratic)
	big := `{"cleaned_resume_text": "` + strings.Repeat("简历正文，", 40000) + `", "work_experience": [{"company": "示例`
	got, how := RepairJSON(big)
	if how != JSONClosed {
		t.Fatalf("how = %d", how)
	}
	if len(got["cleaned_resume_text"].(string)) < 200000 {
		t.Error("the text was lost")
	}
}
