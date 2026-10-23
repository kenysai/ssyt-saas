package recruit

import (
	"reflect"
	"strings"
	"testing"
)

func qmap(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func goodChoice(stem string, answer any, score int) map[string]any {
	return qmap("type", "single_choice", "dimension", "基础知识", "question", stem,
		"options", []any{"A. 一", "B. 二", "C. 三", "D. 四"}, "answer", answer, "score", float64(score))
}

func goodShort(stem string, points any, score int) map[string]any {
	return qmap("type", "short_answer", "dimension", "简历真实性核验", "question", stem, "scoring_points", points, "score", float64(score))
}

func paperOf(qs ...any) map[string]any {
	return qmap("duration_minutes", float64(45), "total_score", float64(999), "questions", qs)
}

func TestNormalizeKeepsAGoodPaper(t *testing.T) {
	p := normalizeExamPaper(paperOf(
		goodChoice("单选题", "B", 40),
		qmap("type", "multiple_choice", "dimension", "岗位核心技能", "question", "多选", "options", []any{"A. a", "B. b", "C. c"}, "answer", []any{"C", "A"}, "score", float64(20)),
		goodShort("简答", []any{"要点一", "要点二"}, 20),
		qmap("type", "code", "dimension", "解决问题能力", "question", "代码", "language", "Python", "scoring_points", []any{"思路"}, "score", float64(20)),
	))
	if len(p.Questions) != 4 || p.TotalScore != 100 || p.DurationMinutes != 45 || p.Version != 1 {
		t.Fatalf("unexpected paper %+v", p)
	}
	if p.Questions[0].Answer != "B" {
		t.Errorf("single answer %v", p.Questions[0].Answer)
	}
	if !reflect.DeepEqual(p.Questions[1].Answer, []string{"A", "C"}) {
		t.Errorf("multiple answer must be sorted letters, got %v", p.Questions[1].Answer)
	}
	if !reflect.DeepEqual(p.Questions[2].ScoringPoints, []string{"要点一", "要点二"}) {
		t.Errorf("points %v", p.Questions[2].ScoringPoints)
	}
	if p.Questions[3].Language != "python" {
		t.Errorf("language %q", p.Questions[3].Language)
	}
	sum := 0
	for i, q := range p.Questions {
		sum += q.Score
		if q.ID != i+1 {
			t.Errorf("question %d has id %d", i, q.ID)
		}
	}
	if sum != 100 {
		t.Errorf("scores add up to %d, want 100", sum)
	}
}

func TestNormalizeDropsWhatCannotBeGraded(t *testing.T) {
	cases := []struct {
		name string
		q    map[string]any
	}{
		{"unknown type (rims turned it into a short answer without points)", qmap("type", "essay", "question", "x", "scoring_points", []any{"a"}, "score", float64(5))},
		{"no type", qmap("question", "x", "score", float64(5))},
		{"empty stem", goodChoice("   ", "A", 5)},
		{"answer outside the options", goodChoice("x", "E", 5)},
		{"answer that is not a letter", goodChoice("x", "第一个", 5)},
		{"single choice with two answers", goodChoice("x", []any{"A", "B"}, 5)},
		{"no answer", goodChoice("x", nil, 5)},
		{"one option", qmap("type", "single_choice", "question", "x", "options", []any{"A. only"}, "answer", "A", "score", float64(5))},
		{"seven options", qmap("type", "single_choice", "question", "x", "options", []any{"a", "b", "c", "d", "e", "f", "g"}, "answer", "A", "score", float64(5))},
		{"an empty option", qmap("type", "single_choice", "question", "x", "options", []any{"a", " ", "c"}, "answer", "A", "score", float64(5))},
		{"a short answer without points", goodShort("x", []any{}, 5)},
		{"a short answer with blank points", goodShort("x", "  \n ", 5)},
		{"a question that is not an object", nil},
	}
	for _, c := range cases {
		var raw any = c.q
		if c.q == nil {
			raw = "not an object"
		}
		p := normalizeExamPaper(paperOf(raw, goodChoice("keeper", "A", 10)))
		if len(p.Questions) != 1 || p.Questions[0].Question != "keeper" {
			t.Errorf("%s: want only the good question to stay, got %+v", c.name, p.Questions)
		}
	}
}

func TestNormalizeEmptyAndTruncated(t *testing.T) {
	for name, data := range map[string]map[string]any{
		"empty object":      {},
		"no questions":      paperOf(),
		"questions of nil":  {"questions": nil},
		"questions a text":  {"questions": "none"},
		"all of them wrong": paperOf(qmap("type", "x"), qmap("question", "y")),
	} {
		if p := normalizeExamPaper(data); len(p.Questions) != 0 {
			t.Errorf("%s: want no question, got %d", name, len(p.Questions))
		}
	}
}

func TestNormalizeLabelsOptionsAndKeepsLabelled(t *testing.T) {
	p := normalizeExamPaper(paperOf(qmap("type", "single_choice", "question", "x", "options", []any{"alpha", "B、beta", "c) gamma"}, "answer", "b", "score", float64(5))))
	got := p.Questions[0]
	if !reflect.DeepEqual(got.Options, []string{"A. alpha", "B、beta", "c) gamma"}) {
		t.Errorf("options %v", got.Options)
	}
	if got.Answer != "B" {
		t.Errorf("a lower-case answer letter must become upper-case, got %v", got.Answer)
	}
}

func TestNormalizeAnswerForms(t *testing.T) {
	for _, c := range []struct {
		in   any
		n    int
		want []string
	}{
		{"A", 4, []string{"A"}},
		{" c ", 4, []string{"C"}},
		{"A,C", 4, []string{"A", "C"}},
		{"AC", 4, []string{"A", "C"}},
		{"C，A", 4, []string{"A", "C"}},
		{[]any{"B", "B", "A"}, 4, []string{"A", "B"}},
		{"B. the text of the option", 4, []string{"B"}},
		{"D", 3, nil},
		{[]any{"A", "G"}, 6, nil},
		{[]any{"A", 3.0}, 4, nil},
		{"Apple", 4, nil},
		{"", 4, nil},
		{nil, 4, nil},
		{7.0, 4, nil},
	} {
		if got := parseLetters(c.in, c.n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("parseLetters(%#v, %d) = %v, want %v", c.in, c.n, got, c.want)
		}
	}
}

func TestSplitScoringPoints(t *testing.T) {
	for _, c := range []struct {
		name string
		in   any
		want []string
	}{
		{"a list", []any{" 要点一 ", "", "要点二"}, []string{"要点一", "要点二"}},
		{"lines", "要点一\n要点二\r\n要点三", []string{"要点一", "要点二", "要点三"}},
		{"semicolons", "要点一；要点二;要点三", []string{"要点一", "要点二", "要点三"}},
		{"numbered lines", "1. 要点一\n2、要点二\n（3）要点三", []string{"要点一", "要点二", "要点三"}},
		{"inline numbering", "1. 要点一 2. 要点二 3. 要点三", []string{"要点一", "要点二", "要点三"}},
		{"inline numbering with a head", "评分要点：1) 要点一 2) 要点二", []string{"评分要点：", "要点一", "要点二"}},
		{"bullets", "- 要点一\n• 要点二", []string{"要点一", "要点二"}},
		{"one text that does not split", "解释清楚原理并举例说明", []string{"解释清楚原理并举例说明"}},
		{"nothing", "   ", nil},
		{"not text", 42.0, nil},
		{"nil", nil, nil},
	} {
		if got := splitScoringPoints(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %#v, want %#v", c.name, got, c.want)
		}
	}
	long := splitScoringPoints([]any{strings.Repeat("长", 900)})
	if len(long) != 1 || runeLen(long[0]) != examMaxPointRunes {
		t.Errorf("a point is cut to %d characters, got %d", examMaxPointRunes, runeLen(long[0]))
	}
	many := make([]any, 30)
	for i := range many {
		many[i] = "p"
	}
	if got := splitScoringPoints(many); len(got) != examMaxPointsPerQ {
		t.Errorf("at most %d points are kept, got %d", examMaxPointsPerQ, len(got))
	}
}

func TestDistributeScoreIsExactlyTotal(t *testing.T) {
	for _, c := range []struct {
		name    string
		weights []int
		want    []int
	}{
		{"seven equal questions (100/7)", []int{10, 10, 10, 10, 10, 10, 10}, []int{15, 15, 14, 14, 14, 14, 14}},
		{"already 100", []int{8, 10, 15, 20, 47}, []int{8, 10, 15, 20, 47}},
		{"model scores add up to 120", []int{60, 60}, []int{50, 50}},
		{"one question", []int{7}, []int{100}},
		{"no weights at all", []int{0, 0, 0, 0}, []int{25, 25, 25, 25}},
		{"a missing weight counts as the average", []int{10, 0, 10}, []int{34, 33, 33}},
		{"negative weight", []int{-5, 10}, []int{50, 50}},
		{"thirds", []int{1, 1, 1}, []int{34, 33, 33}},
	} {
		got := distributeExamScore(c.weights, 100)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// whatever the weights, the sum is exact and nobody gets 0
	weights := make([]int, 30)
	for i := range weights {
		weights[i] = 1
	}
	weights[0] = 5000
	got := distributeExamScore(weights, 100)
	sum := 0
	for _, g := range got {
		sum += g
		if g < 1 {
			t.Fatalf("a question got %d points: %v", g, got)
		}
	}
	if sum != 100 {
		t.Fatalf("sum %d: %v", sum, got)
	}
	// a weight the model made up far beyond any score must not overflow the arithmetic into negative points
	huge := distributeExamScore([]int{100000000000000000, 100000000000000000, 100000000000000000}, 100)
	if !reflect.DeepEqual(huge, []int{34, 33, 33}) {
		t.Errorf("huge weights: %v", huge)
	}
	if distributeExamScore(nil, 100) != nil {
		t.Error("no questions, no scores")
	}
}

func TestNormalizeCapsTheNumberOfQuestions(t *testing.T) {
	var qs []any
	for i := 0; i < 50; i++ {
		qs = append(qs, goodChoice("q", "A", 1))
	}
	if p := normalizeExamPaper(paperOf(qs...)); len(p.Questions) != examMaxQuestions {
		t.Errorf("a paper keeps %d questions at most, got %d", examMaxQuestions, len(p.Questions))
	}
}

func TestNormalizeDurationAndDimension(t *testing.T) {
	d := paperOf(qmap("type", "short_answer", "dimension", "随便", "question", "x", "scoring_points", "a", "score", "7"))
	d["duration_minutes"] = float64(5000)
	p := normalizeExamPaper(d)
	if p.DurationMinutes != examMaxDurationMin {
		t.Errorf("duration %d, want it capped at %d", p.DurationMinutes, examMaxDurationMin)
	}
	if p.Questions[0].Dimension != DimCore {
		t.Errorf("an unknown dimension is filed under %s, got %q", DimCore, p.Questions[0].Dimension)
	}
	d["duration_minutes"] = float64(-3)
	if normalizeExamPaper(d).DurationMinutes != 0 {
		t.Error("a negative duration is no limit")
	}
	d["duration_minutes"] = "40"
	if normalizeExamPaper(d).DurationMinutes != 40 {
		t.Error("a duration given as text is read")
	}
}
