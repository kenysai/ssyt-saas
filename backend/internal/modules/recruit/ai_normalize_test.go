package recruit

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func obj(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("bad test JSON: %v", err)
	}
	return m
}

func TestNormalizeBasics(t *testing.T) {
	long := strings.Repeat("长", 300)
	b := normalizeBasics(obj(t, `{"name":"  张三 ","phone":" 138-0000-0000","email":"a@b.cn","base_city":"`+long+`",
		"years_of_experience":"7","age":2024,"expected_salary":25,"source":null}`)["x"])
	if b != (Basics{}) {
		t.Errorf("a missing object is the zero value, got %+v", b)
	}
	m := obj(t, `{"b":{"name":"  张三 ","phone":" 138-0000-0000","email":"a@b.cn","base_city":"`+long+`","years_of_experience":"7","age":2024,"expected_salary":25,"source":null}}`)
	b = normalizeBasics(m["b"])
	if b.Name != "张三" || b.Phone != "138-0000-0000" || b.Email != "a@b.cn" {
		t.Errorf("trimmed texts: %+v", b)
	}
	if n := textRunes(b.BaseCity); n != maxCityLen {
		t.Errorf("city is cut to its column (%d), got %d", maxCityLen, n)
	}
	if b.YearsOfExperience != 7 {
		t.Errorf("a number written as a string is read: %d", b.YearsOfExperience)
	}
	if b.Age != 0 {
		t.Errorf("an implausible age (2024) is unknown (0), got %d", b.Age)
	}
	if b.ExpectedSalary != "25" || b.Source != "" {
		t.Errorf("number as text, null as empty: %+v", b)
	}
}

func TestNormalizeEducationKeepsOnlyKnownWords(t *testing.T) {
	e := normalizeEducation(obj(t, `{"highest_degree":"研究生","fulltime_degree":"硕士","bachelor_path":"统招",
		"history":[{"school":"华中科技大学","major":"计算机","degree":"硕士","period":"2016-2019","type":"全日制统招"},
		           {"school":"","major":""}, "x"],"raw":"abc"}`))
	if e.HighestDegree != "" || e.FulltimeDegree != "硕士" || e.BachelorPath != "统招" {
		t.Errorf("degrees: %+v", e)
	}
	if len(e.History) != 1 || e.History[0].School != "华中科技大学" {
		t.Errorf("an entry without school and major is dropped, a non-object too: %+v", e.History)
	}
	if got := normalizeEducation(nil); got.History == nil || len(got.History) != 0 || got.Raw != "" {
		t.Errorf("nothing given: %+v", got)
	}
	if got := normalizeEducation(obj(t, `{"bachelor_path":"自学考试"}`)); got.BachelorPath != "" {
		t.Errorf("an unknown path is dropped: %+v", got)
	}
}

func TestNormalizeStructure(t *testing.T) {
	st := normalizeStructure(
		[]any{map[string]any{"company": " A 公司 ", "period": "2020 - 至今", "title": "工程师", "duties": "x"}, "junk", 3.0},
		[]any{map[string]any{"name": "P", "tech_stack": "Go、Redis, MySQL / K8s"},
			map[string]any{"name": "Q", "tech_stack": []any{"Vue", " ", 5.0}}})
	if len(st.Work) != 1 || st.Work[0].Company != "A 公司" {
		t.Errorf("work: %+v", st.Work)
	}
	if !reflect.DeepEqual(st.Projects[0].TechStack, []string{"Go", "Redis", "MySQL", "K8s"}) {
		t.Errorf("a string stack is split on the separators: %v", st.Projects[0].TechStack)
	}
	if !reflect.DeepEqual(st.Projects[1].TechStack, []string{"Vue", "5"}) {
		t.Errorf("list stack: %v", st.Projects[1].TechStack)
	}
	many := make([]any, 40)
	for i := range many {
		many[i] = map[string]any{"company": "c"}
	}
	if got := normalizeStructure(many, nil); len(got.Work) != maxExperiences {
		t.Errorf("work entries are capped at %d, got %d", maxExperiences, len(got.Work))
	}
	if !normalizeStructure(nil, nil).Empty() || normalizeStructure(nil, nil).Work == nil {
		t.Error("nothing found is an empty structure with empty lists, not nulls")
	}
}

func TestNormalizeSkills(t *testing.T) {
	got := normalizeSkills([]any{
		map[string]any{"skill": "Vue", "level": "熟悉"},
		map[string]any{"skill": "vue", "level": "精通"},  // same name, any case: once
		map[string]any{"skill": "Go", "level": "大师"},   // level not allowed
		map[string]any{"skill": "", "level": "掌握"},     // no name
		map[string]any{"skill": "MySQL", "level": "会"}, // 会 is allowed
		"x",
	})
	want := []Skill{{"Vue", "熟悉"}, {"MySQL", "会"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	many := make([]any, 60)
	for i := range many {
		many[i] = map[string]any{"skill": strings.Repeat("s", 1) + string(rune('a'+i%26)) + string(rune('a'+i/26)), "level": "了解"}
	}
	if n := len(normalizeSkills(many)); n != 40 {
		t.Errorf("at most 40 skills, got %d", n)
	}
}

func TestNormalizeMandatory(t *testing.T) {
	m := normalizeMandatory(obj(t, `{"passed":"true","summary":"  ok ","items":[
		{"requirement":"本科以上","met":"是","evidence":"硕士"},
		{"requirement":"5年Go","met":"false","evidence":"2年"},
		{"requirement":"","met":true},
		{"requirement":"x","met":0}]}`))
	if m.Passed {
		t.Error("an unmet item makes the verdict fail whatever 'passed' says")
	}
	if len(m.Items) != 3 || !m.Items[0].Met || m.Items[1].Met || m.Items[2].Met {
		t.Errorf("items: %+v", m.Items)
	}
	if all := normalizeMandatory(obj(t, `{"passed":false,"items":[{"requirement":"a","met":true}]}`)); !all.Passed {
		t.Error("every item met is a pass, whatever the model wrote in 'passed'")
	}
	empty := normalizeMandatory(obj(t, `{"passed":false,"items":[],"summary":"x"}`))
	if !empty.Passed || len(empty.Items) != 0 {
		t.Errorf("no items => passed: %+v", empty)
	}
	if got := normalizeMandatory(nil); !got.Passed || got.Items == nil || got.Summary != "" {
		t.Errorf("nothing => the default verdict: %+v", got)
	}
	longReq := strings.Repeat("要", 500)
	if got := normalizeMandatory(map[string]any{"items": []any{map[string]any{"requirement": longReq, "met": true, "evidence": longReq}}}); textRunes(got.Items[0].Requirement) != 120 || textRunes(got.Items[0].Evidence) != 200 {
		t.Errorf("requirement 120 and evidence 200 characters at most: %d %d", textRunes(got.Items[0].Requirement), textRunes(got.Items[0].Evidence))
	}
	many := make([]any, 30)
	for i := range many {
		many[i] = map[string]any{"requirement": "r", "met": true}
	}
	if got := normalizeMandatory(map[string]any{"items": many}); len(got.Items) != 20 {
		t.Errorf("at most 20 items, got %d", len(got.Items))
	}
}

func TestNormalizeScore(t *testing.T) {
	sc, ok := normalizeScore(obj(t, `{"total_score":78.6,"dimensions":{"tech_match":"80","background_match":120,"stability_match":-5},
		"core_advantages":["a",""," b "],"risk_warnings":"one risk","interview_suggestions":["1. x","2. y"]}`))
	if !ok || sc.TotalScore != 79 {
		t.Fatalf("total rounds to 79: %+v ok=%v", sc, ok)
	}
	if sc.Dimensions.TechMatch == nil || *sc.Dimensions.TechMatch != 80 {
		t.Errorf("a string number is read: %+v", sc.Dimensions)
	}
	if *sc.Dimensions.BackgroundMatch != 100 || *sc.Dimensions.StabilityMatch != 0 {
		t.Errorf("sub-scores are clamped to 0..100: %d %d", *sc.Dimensions.BackgroundMatch, *sc.Dimensions.StabilityMatch)
	}
	if !reflect.DeepEqual(sc.CoreAdvantages, []string{"a", "b"}) || !reflect.DeepEqual(sc.RiskWarnings, []string{"one risk"}) {
		t.Errorf("lists: %v %v", sc.CoreAdvantages, sc.RiskWarnings)
	}
	if sc.InterviewSuggestions != "1. x\n2. y" {
		t.Errorf("a list of suggestions is joined by lines: %q", sc.InterviewSuggestions)
	}
	if over, _ := normalizeScore(map[string]any{"total_score": 250.0}); over.TotalScore != 100 {
		t.Errorf("a total over 100 is 100, got %d", over.TotalScore)
	}
	if neg, _ := normalizeScore(map[string]any{"total_score": -3.0}); neg.TotalScore != 0 {
		t.Errorf("a negative total is 0, got %d", neg.TotalScore)
	}
	part, ok := normalizeScore(map[string]any{"total_score": 60.0})
	if !ok || part.Dimensions.TechMatch != nil || part.Dimensions.BackgroundMatch != nil {
		t.Errorf("a sub-score the model did not give stays nil, never 60: %+v", part.Dimensions)
	}
}

// The one rule that keeps a made-up score out: no total_score is a failure, never a default (rims filled in 60).
func TestNoTotalScoreIsNotAScore(t *testing.T) {
	for name, in := range map[string]any{
		"missing": map[string]any{"dimensions": map[string]any{"tech_match": 80.0}},
		"null":    map[string]any{"total_score": nil},
		"text":    map[string]any{"total_score": "高"},
		"unit":    map[string]any{"total_score": "78分"},
		"none":    nil,
	} {
		if sc, ok := normalizeScore(in); ok {
			t.Errorf("%s: accepted as %+v", name, sc)
		}
	}
	// and through the whole reply: something is there (skills), but no score => not an analysis
	a, empty := parseAnalysis(obj(t, `{"mandatory":{"passed":true,"items":[]},"score":{"dimensions":{"tech_match":70}},"skills":[{"skill":"Go","level":"熟悉"}]}`))
	if a != nil || !empty {
		t.Errorf("a reply without total_score must not become an Analysis: %+v", a)
	}
}

func TestEmptyAnalysisSkeleton(t *testing.T) {
	for name, s := range map[string]string{
		"object":        `{}`,
		"zero":          `{"mandatory":{"passed":true,"items":[]},"score":{"total_score":0},"skills":[]}`,
		"no score":      `{"mandatory":{"passed":true,"items":[]},"skills":[]}`,
		"score as text": `{"score":{"total_score":"x"}}`,
	} {
		if !isEmptyAnalysis(obj(t, s)) {
			t.Errorf("%s should be the empty skeleton", name)
		}
	}
	for name, s := range map[string]string{
		"score":     `{"score":{"total_score":55}}`,
		"items":     `{"score":{"total_score":0},"mandatory":{"items":[{"requirement":"x","met":false}]}}`,
		"skills":    `{"score":{"total_score":0},"skills":[{"skill":"Go","level":"了解"}]}`,
		"score str": `{"score":{"total_score":"72"}}`,
	} {
		if isEmptyAnalysis(obj(t, s)) {
			t.Errorf("%s is not empty", name)
		}
	}
	// zero with must-have items is a real analysis: a candidate can be scored 0 after the soft deductions
	a, empty := parseAnalysis(obj(t, `{"score":{"total_score":0},"mandatory":{"items":[{"requirement":"x","met":false}]}}`))
	if empty || a == nil || a.Score.TotalScore != 0 || a.Mandatory.Passed {
		t.Errorf("score 0 with an unmet item: %+v empty=%v", a, empty)
	}
}

func TestJSONNumber(t *testing.T) {
	for in, want := range map[any]float64{5.0: 5, "5": 5, " 7.5 ": 7.5, "-2": -2} {
		if got, ok := jsonNumber(in); !ok || got != want {
			t.Errorf("%v: got %v %v", in, got, ok)
		}
	}
	for _, bad := range []any{"", "abc", "5分", nil, true, []any{}} {
		if _, ok := jsonNumber(bad); ok {
			t.Errorf("%v is not a number", bad)
		}
	}
}
