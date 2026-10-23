package report

import (
	"math"
	"testing"
)

func TestSalaryBucket(t *testing.T) {
	cases := []struct{ text, want string }{
		{"", SalaryUnset},
		{"面议", SalaryUnset},
		{"薪资面议，可谈", SalaryUnset},
		{"10K", SalaryUnder15},
		{"14", SalaryUnder15},
		{"15K", Salary15to25},
		{"20-25K", Salary15to25},
		{"24K以上", Salary15to25},
		{"25-30K", Salary25to35}, // the first number counts, as in rims
		{"34K", Salary25to35},
		{"35K", SalaryOver35},
		{"50-60K", SalaryOver35},
		{"12.5K", SalaryUnder15}, // the whole part
		// yuan: the first number is 1000 or more, rims read 20000 as 20000K and put everybody in the top bucket
		{"20000-25000", Salary15to25},
		{"8000", SalaryUnder15},
		{"1000", SalaryUnder15},
		{"999", SalaryOver35}, // under 1000 stays K: 999K
		{"25000元/月", Salary25to35},
		{"35000", SalaryOver35},
		{"14999", SalaryUnder15},
		{"15000", Salary15to25},
		{"99999999999999999999", SalaryOver35}, // does not fit an int
		// ten thousand yuan
		{"2.5万", Salary25to35},
		{"1.5万-2万", Salary15to25},
		{"1.5-2万", Salary15to25},
		{"2万", Salary15to25},
		{"0.8万", SalaryUnder15},
		{"3万", Salary25to35},
		{"3.5万", SalaryOver35},
	}
	for _, c := range cases {
		if got := salaryBucket(c.text); got != c.want {
			t.Errorf("salaryBucket(%q) = %s, want %s", c.text, got, c.want)
		}
	}
}

func TestExperienceBucket(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		years *int
		want  string
	}{
		{nil, ExpFresh}, {n(0), ExpFresh}, {n(-1), ExpFresh},
		{n(1), Exp1to2}, {n(2), Exp1to2}, {n(3), Exp3to4}, {n(4), Exp3to4},
		{n(5), Exp5to7}, {n(7), Exp5to7}, {n(8), Exp8Plus}, {n(30), Exp8Plus},
	}
	for _, c := range cases {
		if got := experienceBucket(c.years); got != c.want {
			t.Errorf("experienceBucket(%v) = %s, want %s", c.years, got, c.want)
		}
	}
}

func TestSummarize(t *testing.T) {
	if got := summarize(nil); got != (DayStats{}) {
		t.Fatalf("no values: %+v", got)
	}
	if got := summarize([]float64{7}); got.N != 1 || got.AvgDays != 7 || got.Median != 7 || got.P90 != 7 {
		t.Fatalf("one value: %+v", got)
	}
	// 1..10: mean 5.5, median 5.5, p90 = 9.1 (linear between the 9th and 10th, like percentile_cont)
	vals := []float64{10, 1, 9, 2, 8, 3, 7, 4, 6, 5}
	got := summarize(vals)
	if got.N != 10 || got.AvgDays != 5.5 || got.Median != 5.5 || math.Abs(got.P90-9.1) > 1e-9 {
		t.Fatalf("1..10: %+v", got)
	}
	if vals[0] != 10 {
		t.Error("summarize must not reorder its input")
	}
	if got := summarize([]float64{1, 1, 1, 100}); got.Median != 1 || got.AvgDays != 25.8 {
		t.Fatalf("an outlier moves the mean, not the median: %+v", got)
	}
}

func TestAttentionFlags(t *testing.T) {
	base := jobFacts{Open: true, Headcount: 2, Active: 4, Stalled: 0, Pending: 1, OldestPendingDays: 1, OldestOfferWaitDays: -1}
	has := func(f jobFacts, flag string) bool {
		for _, x := range attentionFlags(f) {
			if x == flag {
				return true
			}
		}
		return false
	}
	if got := attentionFlags(base); len(got) != 0 {
		t.Fatalf("a healthy job has no flag: %v", got)
	}
	if attentionFlags(base) == nil {
		t.Fatal("no flags is an empty list, not null")
	}
	cases := []struct {
		name string
		flag string
		hit  func(*jobFacts)
		miss func(*jobFacts)
	}{
		{"nobody in hand", FlagNoActive, func(f *jobFacts) { f.Active = 0 }, func(f *jobFacts) { f.Active = 1 }},
		{"nobody in hand, but the job is closed", FlagNoActive, nil, func(f *jobFacts) { f.Active, f.Open = 0, false }},
		{"3 in hand, 1 stale = 33%", FlagStalled, func(f *jobFacts) { f.Active, f.Stalled = 3, 1 }, func(f *jobFacts) { f.Active, f.Stalled = 3, 0 }},
		{"10 in hand, 3 stale = exactly 30%", FlagStalled, func(f *jobFacts) { f.Active, f.Stalled = 10, 3 }, func(f *jobFacts) { f.Active, f.Stalled = 10, 2 }},
		{"2 in hand all stale: too few to say", FlagStalled, nil, func(f *jobFacts) { f.Active, f.Stalled = 2, 2 }},
		{"5 waiting, the oldest 8 days", FlagReviewBacklog, func(f *jobFacts) { f.Pending, f.OldestPendingDays = 5, 8 }, func(f *jobFacts) { f.Pending, f.OldestPendingDays = 5, 7 }},
		{"4 waiting a long time", FlagReviewBacklog, nil, func(f *jobFacts) { f.Pending, f.OldestPendingDays = 4, 30 }},
		{"offer unanswered for 6 days", FlagOfferWaiting, func(f *jobFacts) { f.OldestOfferWaitDays = 6 }, func(f *jobFacts) { f.OldestOfferWaitDays = 5 }},
		{"no offer waiting", FlagOfferWaiting, nil, func(f *jobFacts) { f.OldestOfferWaitDays = -1 }},
		{"somebody should have started", FlagOnboardOverdue, func(f *jobFacts) { f.OnboardOverdue = 1 }, func(f *jobFacts) { f.OnboardOverdue = 0 }},
		{"headcount reached", FlagFullButOpen, func(f *jobFacts) { f.Onboarded = 2 }, func(f *jobFacts) { f.Onboarded = 1 }},
		{"headcount reached, job closed", FlagFullButOpen, nil, func(f *jobFacts) { f.Onboarded, f.Open = 2, false }},
	}
	for _, c := range cases {
		if c.hit != nil {
			f := base
			c.hit(&f)
			if !has(f, c.flag) {
				t.Errorf("%s: want %s, got %v", c.name, c.flag, attentionFlags(f))
			}
		}
		if c.miss != nil {
			f := base
			c.miss(&f)
			if has(f, c.flag) {
				t.Errorf("%s: %s must not be set, got %v", c.name, c.flag, attentionFlags(f))
			}
		}
	}
}

func TestAttentionScoreAndOrder(t *testing.T) {
	if got := attentionScore([]string{FlagOnboardOverdue, FlagOfferWaiting, FlagStalled, FlagNoActive, FlagReviewBacklog, FlagFullButOpen}); got != 12 {
		t.Fatalf("3+3+2+2+1+1 = 12, got %d", got)
	}
	if attentionScore(nil) != 0 {
		t.Fatal("no flags, no score")
	}
	rows := []JobRow{
		{JobID: 1, Title: "B", AttentionScore: 2, OpenDays: 10},
		{JobID: 2, Title: "A", AttentionScore: 5, OpenDays: 1},
		{JobID: 3, Title: "C", AttentionScore: 2, OpenDays: 30},
		{JobID: 4, Title: "A", AttentionScore: 2, OpenDays: 10},
		{JobID: 5, Title: "A", AttentionScore: 2, OpenDays: 10},
	}
	sortByAttention(rows)
	var ids []int
	for _, r := range rows {
		ids = append(ids, r.JobID)
	}
	want := []int{2, 3, 4, 5, 1} // score, then the older vacancy, then the title, then the id
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("order %v, want %v", ids, want)
		}
	}
}
