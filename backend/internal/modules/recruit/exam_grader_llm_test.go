package recruit

import "testing"

func llmTestPaper() ExamPaper {
	return ExamPaper{Questions: []ExamQuestion{
		{ID: 1, Type: QSingle, Score: 10},
		{ID: 2, Type: QShort, Score: 20},
		{ID: 3, Type: QCode, Score: 30},
	}}
}

var llmAnswered = map[string]any{"2": "an answer", "3": "func main() {}"}

func TestParseExamGradingRequiresANumberForEveryQuestion(t *testing.T) {
	for name, got := range map[string]any{
		"null":        nil,
		"a word":      "待定",
		"empty":       "",
		"a boolean":   true,
		"a list":      []any{1},
		"an object":   map[string]any{"v": 1},
		"not a score": "n/a",
	} {
		data := map[string]any{"per_question": []any{
			map[string]any{"id": 2.0, "got": 5.0},
			map[string]any{"id": 3.0, "got": got},
		}}
		if _, ok := parseExamGrading(data, llmTestPaper(), llmAnswered); ok {
			t.Errorf("%s: a got that is no number must fail the grading, not become 0", name)
		}
	}
	// numbers and numeric strings are scores; 0 is a score
	data := map[string]any{"per_question": []any{
		map[string]any{"id": 2.0, "got": "7"},
		map[string]any{"id": 3.0, "got": 0.0},
	}}
	g, ok := parseExamGrading(data, llmTestPaper(), llmAnswered)
	if !ok || g.Questions[2].Got != 7 || g.Questions[3].Got != 0 {
		t.Errorf("%+v %v", g, ok)
	}
}

func TestParseExamGradingScoresAnUnansweredQuestionZero(t *testing.T) {
	data := map[string]any{"per_question": []any{
		map[string]any{"id": 2.0, "got": 15.0, "comment": "ok"},
		map[string]any{"id": 3.0, "got": 25.0, "comment": "generous"},
	}}
	// question 2 has an answer, question 3 is blank or missing
	for name, answers := range map[string]map[string]any{
		"missing": {"2": "an answer"},
		"blank":   {"2": "an answer", "3": "  \n "},
		"null":    {"2": "an answer", "3": nil},
	} {
		g, ok := parseExamGrading(data, llmTestPaper(), answers)
		if !ok {
			t.Fatalf("%s: not ok", name)
		}
		if g.Questions[2].Got != 15 {
			t.Errorf("%s: the answered question keeps the model's score: %d", name, g.Questions[2].Got)
		}
		if g.Questions[3].Got != 0 {
			t.Errorf("%s: an unanswered question is 0 whatever the model says: %d", name, g.Questions[3].Got)
		}
	}
}
