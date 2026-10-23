package report

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// The seam for sorting free-text reasons into categories (the notes people write when they pick "other" as the
// reason a candidate was rejected or an offer declined). It is the one place in the recruitment reports where
// reading text could help, and the only candidate for TypeSafe (a Choice question per note, see the M6 design
// section 10.3). It is NOT used yet: no pilot was approved (no real notes to measure it on, and the notes may name
// people, so sending them out needs a decision), so the default is a classifier that classifies nothing and the
// reports show the reasons as they were typed. What is here is the interface, the default, and the rule every
// implementation will live under: it may only ever make a report richer, never slower or broken (bestEffort).

// ReasonKind says which notes are sorted: why a candidate was rejected, or why an offer was declined.
type ReasonKind string

const (
	ReasonReject       ReasonKind = "reject"
	ReasonOfferDecline ReasonKind = "offer_decline"
)

// ReasonClass is the category found for one note. Category "" or a Confidence the implementation is not sure of
// means "no answer": the note stays as it was typed.
type ReasonClass struct {
	Note       string
	Category   string
	Confidence float64
}

// ReasonClassifier sorts notes into the preset categories. An implementation must not alter the data it is given, must
// answer within the context's deadline and must be safe for concurrent use.
type ReasonClassifier interface {
	Classify(ctx context.Context, kind ReasonKind, notes []string) ([]ReasonClass, error)
}

// noopClassifier is the default: no classification (what a missing TYPESAFE_API_KEY, an open circuit or a switched-off
// pilot also amount to).
type noopClassifier struct{}

func (noopClassifier) Classify(context.Context, ReasonKind, []string) ([]ReasonClass, error) {
	return nil, nil
}

// classifyBudget is how long a report waits for a classifier at most.
const classifyBudget = 5 * time.Second

// bestEffortClassify asks the classifier within a time budget and treats any failure (an error, a timeout, a panic
// of a bad implementation) as "no classification": a report never fails or waits longer because of it.
func bestEffortClassify(ctx context.Context, c ReasonClassifier, kind ReasonKind, notes []string, log *zap.Logger) (out []ReasonClass) {
	if c == nil || len(notes) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, classifyBudget)
	defer cancel()
	type result struct {
		classes []ReasonClass
		err     error
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- result{err: errClassifierPanic}
			}
		}()
		classes, err := c.Classify(ctx, kind, notes)
		done <- result{classes, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			if log != nil {
				log.Warn("reason classification failed; showing the reasons as typed", zap.Error(r.err))
			}
			return nil
		}
		return r.classes
	case <-ctx.Done():
		if log != nil {
			log.Warn("reason classification timed out; showing the reasons as typed")
		}
		return nil
	}
}

var errClassifierPanic = errString("reason classifier panicked")

type errString string

func (e errString) Error() string { return string(e) }
