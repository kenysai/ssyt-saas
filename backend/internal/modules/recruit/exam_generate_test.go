package recruit

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"go.uber.org/zap"
)

// unconfiguredAI is an AI client without a key.
type unconfiguredAI struct{}

func (unconfiguredAI) Configured() bool { return false }
func (unconfiguredAI) Complete(context.Context, string, aiclient.CallOptions, string, string) (aiclient.Result, error) {
	return aiclient.Result{}, aiclient.ErrNotConfigured
}
func (unconfiguredAI) CompleteStream(context.Context, string, aiclient.CallOptions, string, string, func(string)) (aiclient.Result, error) {
	return aiclient.Result{}, aiclient.ErrNotConfigured
}
func (unconfiguredAI) CompleteWithImages(context.Context, string, aiclient.CallOptions, string, string, []aiclient.Image) (aiclient.Result, error) {
	return aiclient.Result{}, aiclient.ErrNotConfigured
}

func collect() (Emit, *[]Event) {
	var evs []Event
	return func(e Event) { evs = append(evs, e) }, &evs
}

// Without an AI key there is nothing to make a paper or a grading with: the stream says so, with the stable code, and
// asks nobody (and needs no database for it).
func TestExamStepsWithoutAnAIKey(t *testing.T) {
	e := &Exam{ai: unconfiguredAI{}, log: zap.NewNop()}
	emit, evs := collect()
	e.RunGenerate(context.Background(), &ExamGeneratePlan{Candidate: &examCandidate{ID: 1}}, emit)
	last := (*evs)[len(*evs)-1]
	if last["stage"] != "error" || last["code"] != sseCodeAINotConfig || last["msg"] == "" {
		t.Errorf("generate: %v", *evs)
	}

	g := &LLMExamGrader{Client: unconfiguredAI{}, Log: zap.NewNop()}
	if _, err := g.Grade(context.Background(), ExamGradeInput{}, ExamGradeProgress{}); err == nil || failureCode(err) != sseCodeAINotConfig {
		t.Errorf("grade: %v", err)
	}
}
