package recruit

import "testing"

func TestGradeChoice(t *testing.T) {
	single := ExamQuestion{ID: 1, Type: QSingle, Answer: "B", Score: 8}
	multi := ExamQuestion{ID: 2, Type: QMultiple, Answer: []any{"A", "C"}, Score: 10}
	multiS := ExamQuestion{ID: 3, Type: QMultiple, Answer: []string{"A", "C"}, Score: 10}
	for _, c := range []struct {
		name string
		q    ExamQuestion
		ans  any
		want int
	}{
		{"single right", single, "B", 8},
		{"single wrong", single, "A", 0},
		{"single unanswered", single, nil, 0},
		{"single empty", single, "", 0},
		{"single answered with a list of one", single, []any{"B"}, 8},
		{"single answered with two letters", single, []any{"B", "C"}, 0},
		{"multiple right", multi, []any{"A", "C"}, 10},
		{"multiple in another order", multi, []any{"C", "A"}, 10},
		{"multiple with a repeated letter", multi, []any{"A", "C", "A"}, 10},
		{"multiple one too few", multi, []any{"A"}, 0},
		{"multiple one too many", multi, []any{"A", "B", "C"}, 0},
		{"multiple wrong", multi, []any{"B", "D"}, 0},
		{"multiple unanswered", multi, nil, 0},
		{"multiple empty list", multi, []any{}, 0},
		{"multiple stored as strings", multiS, []string{"C", "A"}, 10},
		{"a question without a reference answer", ExamQuestion{Type: QSingle, Score: 5}, "A", 0},
		{"an answer of the wrong kind", single, 3.0, 0},
	} {
		if got := gradeChoice(c.q, c.ans); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestGradeObjectiveOnlyTouchesChoiceQuestions(t *testing.T) {
	p := ExamPaper{Questions: []ExamQuestion{
		{ID: 1, Type: QSingle, Answer: "A", Score: 10},
		{ID: 2, Type: QMultiple, Answer: []string{"B", "D"}, Score: 20},
		{ID: 3, Type: QShort, Score: 30, ScoringPoints: []string{"x"}},
		{ID: 4, Type: QCode, Score: 40, ScoringPoints: []string{"y"}},
	}}
	r := gradeObjective(p, map[string]any{"1": "A", "2": []any{"B"}, "3": "a long answer", "4": "code"})
	if r.Got != 10 || r.Full != 30 {
		t.Fatalf("objective score %d/%d, want 10/30", r.Got, r.Full)
	}
	if len(r.ByQuestion) != 2 || r.ByQuestion[1] != 10 || r.ByQuestion[2] != 0 {
		t.Fatalf("per question %v", r.ByQuestion)
	}
	if r := gradeObjective(p, nil); r.Got != 0 || r.Full != 30 {
		t.Fatalf("no answers: %d/%d", r.Got, r.Full)
	}
}
