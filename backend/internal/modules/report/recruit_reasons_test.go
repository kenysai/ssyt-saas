package report

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeClassifier struct {
	fn func(ctx context.Context, kind ReasonKind, notes []string) ([]ReasonClass, error)
}

func (f fakeClassifier) Classify(ctx context.Context, kind ReasonKind, notes []string) ([]ReasonClass, error) {
	return f.fn(ctx, kind, notes)
}

func TestNoopClassifierClassifiesNothing(t *testing.T) {
	got, err := noopClassifier{}.Classify(context.Background(), ReasonReject, []string{"薪资太低"})
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	if out := bestEffortClassify(context.Background(), noopClassifier{}, ReasonReject, []string{"x"}, nil); len(out) != 0 {
		t.Errorf("%v", out)
	}
	if out := bestEffortClassify(context.Background(), nil, ReasonReject, []string{"x"}, nil); out != nil {
		t.Error("no classifier, no answer")
	}
}

// A classifier may only make a report richer: whatever it does wrong, the report gets "no classification" and is not
// delayed beyond the budget.
func TestBestEffortClassifyDegrades(t *testing.T) {
	ok := fakeClassifier{func(context.Context, ReasonKind, []string) ([]ReasonClass, error) {
		return []ReasonClass{{Note: "薪资太低", Category: "薪资差距", Confidence: 0.9}}, nil
	}}
	if got := bestEffortClassify(context.Background(), ok, ReasonOfferDecline, []string{"薪资太低"}, nil); len(got) != 1 || got[0].Category != "薪资差距" {
		t.Errorf("a working classifier answers: %v", got)
	}
	if got := bestEffortClassify(context.Background(), ok, ReasonOfferDecline, nil, nil); got != nil {
		t.Error("no notes, no call")
	}
	for name, c := range map[string]ReasonClassifier{
		"an error": fakeClassifier{func(context.Context, ReasonKind, []string) ([]ReasonClass, error) { return nil, errors.New("429") }},
		"a panic":  fakeClassifier{func(context.Context, ReasonKind, []string) ([]ReasonClass, error) { panic("bug") }},
		"a partial answer with an error": fakeClassifier{func(context.Context, ReasonKind, []string) ([]ReasonClass, error) {
			return []ReasonClass{{Note: "x"}}, errors.New("half")
		}},
	} {
		if got := bestEffortClassify(context.Background(), c, ReasonReject, []string{"x"}, nil); got != nil {
			t.Errorf("%s: want no classification, got %v", name, got)
		}
	}
	// a classifier that never answers costs the report the budget at most, not for ever
	hang := fakeClassifier{func(ctx context.Context, _ ReasonKind, _ []string) ([]ReasonClass, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if got := bestEffortClassify(ctx, hang, ReasonReject, []string{"x"}, nil); got != nil {
		t.Errorf("a hanging classifier: %v", got)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("a hanging classifier held the report for %v", time.Since(start))
	}
}
