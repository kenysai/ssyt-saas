package testutil

import (
	"context"
	"testing"
	"time"
)

// ExamSweep closes every exam whose deadline and grace have passed, like one pass of the production sweeper, and
// returns how many it closed. Several ExamSweep calls at once share the work without doubling it.
func (e *Env) ExamSweep(t testing.TB) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return e.ExamSweeper.Sweep(ctx)
}
