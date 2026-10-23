package recruit

import (
	"errors"
	"strings"
	"testing"
)

func TestManualStatus(t *testing.T) {
	for _, s := range AllStatuses {
		if s == StatusRejected {
			continue
		}
		// any status to any status; rejection input is ignored for them
		ch, err := ManualStatus(s, &Rejection{Reason: "x"})
		if err != nil || ch.To != s || ch.Rejection != nil {
			t.Errorf("%s: %+v %v", s, ch, err)
		}
	}
	if _, err := ManualStatus("乱写", nil); !errors.Is(err, ErrInvalidStatus) {
		t.Errorf("unknown status: %v", err)
	}
	if _, err := ManualStatus(StatusRejected, nil); !errors.Is(err, ErrRejectReasonRequired) {
		t.Errorf("no rejection: %v", err)
	}
	if _, err := ManualStatus(StatusRejected, &Rejection{Reason: "  "}); !errors.Is(err, ErrRejectReasonRequired) {
		t.Errorf("blank reason: %v", err)
	}
	if _, err := ManualStatus(StatusRejected, &Rejection{Reason: strings.Repeat("字", 65)}); !errors.Is(err, ErrRejectReasonTooLong) {
		t.Errorf("long reason: %v", err)
	}
	if _, err := ManualStatus(StatusRejected, &Rejection{Reason: "技能不匹配", Note: strings.Repeat("a", 501)}); !errors.Is(err, ErrRejectNoteTooLong) {
		t.Errorf("long note: %v", err)
	}
	ch, err := ManualStatus(StatusRejected, &Rejection{Reason: strings.Repeat("字", 64), Note: " 备注 "})
	if err != nil || ch.Rejection == nil || ch.Rejection.Note != "备注" {
		t.Errorf("valid rejection: %+v %v", ch, err)
	}
}

func TestToPool(t *testing.T) {
	if _, err := ToPool(ScopePool, StatusReview, PoolInput{}); !errors.Is(err, ErrAlreadyInPool) {
		t.Errorf("already in pool: %v", err)
	}
	p, err := ToPool(ScopePipeline, StatusReview, PoolInput{Reason: " 薪资 ", Tags: []string{" Go ", "Go", "", "Java"}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Reason == nil || *p.Reason != "薪资" || p.Direction != nil || p.Note != nil {
		t.Errorf("patch: %+v", p)
	}
	if len(p.Tags) != 2 || p.Tags[0] != "Go" || p.Tags[1] != "Java" {
		t.Errorf("tags are trimmed and deduplicated: %v", p.Tags)
	}
	var ve *ValidationError
	if _, err := ToPool(ScopePipeline, StatusReview, PoolInput{Reason: strings.Repeat("a", 65)}); !errors.As(err, &ve) || ve.Field != "reason" {
		t.Errorf("long reason: %v", err)
	}
	if _, err := ToPool(ScopePipeline, StatusReview, PoolInput{Tags: []string{strings.Repeat("a", 33)}}); !errors.As(err, &ve) {
		t.Errorf("long tag: %v", err)
	}
	many := make([]string, 21)
	for i := range many {
		many[i] = strings.Repeat("t", i+1)
	}
	if _, err := ToPool(ScopePipeline, StatusReview, PoolInput{Tags: many}); !errors.As(err, &ve) {
		t.Errorf("21 tags: %v", err)
	}
}

func TestCanRecommend(t *testing.T) {
	job := func(n int) *int { return &n }
	cases := []struct {
		name     string
		scope    Scope
		status   Status
		cur      *int
		fromPool bool
		err      error
	}{
		{"rejected to another job", ScopePipeline, StatusRejected, job(1), false, nil},
		{"rejected without a job", ScopePipeline, StatusRejected, nil, false, nil},
		{"pool candidate", ScopePool, StatusReview, nil, true, nil},
		{"pool candidate that is rejected", ScopePool, StatusRejected, nil, true, nil},
		{"active candidate", ScopePipeline, StatusInterview, job(1), false, ErrRecommendNotAllowed},
		{"same job", ScopePipeline, StatusRejected, job(2), false, ErrSameJob},
	}
	for _, c := range cases {
		from, err := CanRecommend(c.scope, c.status, c.cur, 2)
		if !errors.Is(err, c.err) || from != c.fromPool {
			t.Errorf("%s: from=%v err=%v", c.name, from, err)
		}
	}
}

func TestRecommendPatch(t *testing.T) {
	p := Recommend(true, 7)
	if p.JobID != 7 || p.Status.To != StatusReview || p.Status.Rejection != nil || !p.LeavePool {
		t.Errorf("%+v", p)
	}
	if Recommend(false, 7).LeavePool {
		t.Error("a rejected candidate is not in the pool")
	}
}
