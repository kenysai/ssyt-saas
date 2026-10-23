package recruit

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func answersPaper() ExamPaper {
	return ExamPaper{Questions: []ExamQuestion{
		{ID: 1, Type: QSingle, Options: []string{"A. a", "B. b", "C. c"}, Answer: "A", Score: 10},
		{ID: 2, Type: QMultiple, Options: []string{"A. a", "B. b", "C. c", "D. d"}, Answer: []string{"A"}, Score: 10},
		{ID: 3, Type: QShort, ScoringPoints: []string{"x"}, Score: 40},
		{ID: 12, Type: QCode, ScoringPoints: []string{"y"}, Score: 40},
	}}
}

func fieldOf(err error) (code, field string) {
	var ve *ValidationError
	if errors.As(err, &ve) {
		return ve.Code, ve.Field
	}
	return "", ""
}

func TestCleanExamAnswersAccepts(t *testing.T) {
	got, err := cleanExamAnswers(answersPaper(), map[string]any{
		"1": "B", "2": []any{"D", "A", "A"}, "3": "简答", "12": "print(1)",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["1"] != "B" || got["3"] != "简答" || got["12"] != "print(1)" {
		t.Errorf("answers %v", got)
	}
	if l, _ := got["2"].([]string); len(l) != 2 || l[0] != "A" || l[1] != "D" {
		t.Errorf("a multiple choice is stored as sorted, distinct letters, got %v", got["2"])
	}
}

func TestCleanExamAnswersLeavesEmptyOnesOut(t *testing.T) {
	got, err := cleanExamAnswers(answersPaper(), map[string]any{"1": "", "2": []any{}, "3": "   \n ", "12": nil})
	if err != nil || len(got) != 0 {
		t.Fatalf("empty answers are no answers: %v %v", got, err)
	}
	if got, err := cleanExamAnswers(answersPaper(), nil); err != nil || got == nil {
		t.Fatalf("no answers at all is fine and stored as an empty object: %v %v", got, err)
	}
}

func TestCleanExamAnswersRefuses(t *testing.T) {
	for name, in := range map[string]map[string]any{
		"a question that is not in the paper":  {"99": "x"},
		"a key that is not a number":           {"one": "x"},
		"a key with a leading zero":            {"01": "A"},
		"a key with a sign":                    {"+1": "A"},
		"a letter outside the options":         {"1": "D"},
		"a lower-case letter":                  {"1": "a"},
		"two letters for a single choice":      {"1": "AB"},
		"a list for a single choice":           {"1": []any{"A"}},
		"a text for a multiple choice":         {"2": "A"},
		"a letter outside the options (multi)": {"2": []any{"A", "E"}},
		"a number in a multiple choice":        {"2": []any{1.0}},
		"a number as a text answer":            {"3": 5.0},
		"a list as a code answer":              {"12": []any{"x"}},
		"a NUL character":                      {"3": "a\x00b"},
	} {
		_, err := cleanExamAnswers(answersPaper(), in)
		code, field := fieldOf(err)
		if code != codeFieldInvalid || field != "answers" {
			t.Errorf("%s: want RECRUIT_FIELD_INVALID on answers, got %v", name, err)
		}
	}
}

func TestCleanExamAnswersLengths(t *testing.T) {
	if _, err := cleanExamAnswers(answersPaper(), map[string]any{"3": strings.Repeat("字", examMaxShortRunes)}); err != nil {
		t.Errorf("a short answer of exactly %d characters is allowed: %v", examMaxShortRunes, err)
	}
	_, err := cleanExamAnswers(answersPaper(), map[string]any{"3": strings.Repeat("字", examMaxShortRunes+1)})
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Code != codeFieldTooLong || ve.Max != examMaxShortRunes {
		t.Errorf("a short answer over the limit is too long (max %d): %v", examMaxShortRunes, err)
	}
	if _, err := cleanExamAnswers(answersPaper(), map[string]any{"12": strings.Repeat("c", examMaxCodeRunes)}); err != nil {
		t.Errorf("code of exactly %d characters is allowed: %v", examMaxCodeRunes, err)
	}
	if _, err := cleanExamAnswers(answersPaper(), map[string]any{"12": strings.Repeat("c", examMaxCodeRunes+1)}); err == nil {
		t.Error("code over the limit must be refused")
	}
}

func TestCleanExamAnswersAsAWholeStayUnderTheTableLimit(t *testing.T) {
	p := ExamPaper{}
	in := map[string]any{}
	for i := 1; i <= 30; i++ {
		p.Questions = append(p.Questions, ExamQuestion{ID: i, Type: QCode, ScoringPoints: []string{"x"}, Score: 3})
		in[strconv.Itoa(i)] = strings.Repeat("字", examMaxCodeRunes)
	}
	_, err := cleanExamAnswers(p, in)
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Code != codeFieldTooLong || ve.Field != "answers" {
		t.Fatalf("answers that the table would refuse must be refused here first: %v", err)
	}
}
