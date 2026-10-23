package recruit

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
)

func TestTSLevelIsTheMostProbableAndTiesGoLow(t *testing.T) {
	for _, c := range []struct {
		probs []float64
		want  int
	}{
		{[]float64{0.1, 0.2, 0.7}, 2},
		{[]float64{0.6, 0.3, 0.1}, 0},
		{[]float64{0.2, 0.6, 0.2}, 1},
		{[]float64{0.4, 0.4, 0.2}, 0}, // a tie: the lower level
		{[]float64{0.1, 0.45, 0.45}, 1},
		{[]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}, 0}, // spread evenly
		{nil, 0},
	} {
		if got := tsLevel(c.probs); got != c.want {
			t.Errorf("%v: level %d, want %d", c.probs, got, c.want)
		}
	}
}

func TestTSQuestionScoreIsTheShareOfPointsRoundedHalfUp(t *testing.T) {
	for _, c := range []struct {
		levels []int
		full   int
		want   int
	}{
		{[]int{2, 2, 2}, 30, 30},
		{[]int{0, 0, 0}, 30, 0},
		{[]int{1, 1}, 30, 15},
		{[]int{2, 1}, 30, 23}, // 22.5
		{[]int{2, 0, 0}, 30, 10},
		{[]int{1, 0, 0}, 10, 2}, // 1.67
		{[]int{2}, 7, 7},
		{nil, 30, 0},
	} {
		if got := tsQuestionScore(c.levels, c.full); got != c.want {
			t.Errorf("%v of %d: %d, want %d", c.levels, c.full, got, c.want)
		}
	}
}

// stubTS counts what it is asked and fails when told to.
type stubTS struct {
	mu      sync.Mutex
	calls   []typesafe.Request
	failing bool
}

func (s *stubTS) Configured() bool { return true }
func (s *stubTS) Model() string    { return "stub" }
func (s *stubTS) Ask(ctx context.Context, req typesafe.Request) (*typesafe.Response, error) {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	s.mu.Unlock()
	if s.failing {
		return nil, &typesafe.Error{Kind: typesafe.ErrUnavailable}
	}
	return nil, nil
}

func TestTypeSafeGraderNeedsAConfiguredClient(t *testing.T) {
	g := &TypeSafeExamGrader{Client: nil}
	if _, err := g.Grade(context.Background(), ExamGradeInput{}, ExamGradeProgress{}); err == nil {
		t.Fatal("no client, no grading")
	}
}

func TestTypeSafeGraderAsksNothingForEmptyAnswers(t *testing.T) {
	stub := &stubTS{}
	g := &TypeSafeExamGrader{Client: stub}
	p := ExamPaper{Questions: []ExamQuestion{
		{ID: 1, Type: QSingle, Score: 10, Answer: "A", Options: []string{"A. a", "B. b"}},
		{ID: 2, Type: QShort, Score: 30, ScoringPoints: []string{"x"}},
		{ID: 3, Type: QCode, Score: 30, ScoringPoints: []string{"y"}},
		{ID: 4, Type: QShort, Score: 30, ScoringPoints: []string{"z"}},
	}}
	out, err := g.Grade(context.Background(), ExamGradeInput{Paper: p, Answers: map[string]any{"1": "A", "2": "  ", "3": "ab", "4": ""}}, ExamGradeProgress{})
	if err != nil {
		t.Fatal(err)
	}
	if len(stub.calls) != 0 {
		t.Fatalf("%d requests for answers that are empty or under %d characters", len(stub.calls), tsMinAnswerRunes)
	}
	for _, id := range []int{2, 3, 4} {
		if s, ok := out.Questions[id]; !ok || s.Got != 0 || s.NeedsReview {
			t.Errorf("question %d: %+v", id, s)
		}
	}
	if _, ok := out.Questions[1]; ok {
		t.Error("a choice question is not the grader's")
	}
}

func TestTypeSafeGraderFailureFailsTheWholeGrading(t *testing.T) {
	stub := &stubTS{failing: true}
	g := &TypeSafeExamGrader{Client: stub, Concurrency: 2}
	p := ExamPaper{Questions: []ExamQuestion{
		{ID: 1, Type: QShort, Score: 50, ScoringPoints: []string{"x"}},
		{ID: 2, Type: QShort, Score: 50, ScoringPoints: []string{"y"}},
	}}
	out, err := g.Grade(context.Background(), ExamGradeInput{Paper: p, Answers: map[string]any{"1": "一个回答", "2": "另一个回答"}}, ExamGradeProgress{})
	if err == nil || out != nil {
		t.Fatalf("a failed request means no grading, got %v %v", out, err)
	}
	if !strings.Contains(err.Error(), "unavailable") {
		t.Errorf("%v", err)
	}
}
