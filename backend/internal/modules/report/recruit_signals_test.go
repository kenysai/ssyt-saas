package report

import "testing"

func TestDetectRateSignal(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		cur, base Counts
		want      bool
	}{
		{"pass rate collapses 80% -> 40% on enough people", SignalInterviewPassLow, Counts{8, 20}, Counts{160, 200}, true},
		{"too few people this period say nothing", SignalInterviewPassLow, Counts{0, 7}, Counts{160, 200}, false},
		{"exactly the minimum this period is judged", SignalInterviewPassLow, Counts{2, 8}, Counts{160, 200}, true},
		{"baseline one person short says nothing", SignalInterviewPassLow, Counts{2, 8}, Counts{24, 29}, false},
		{"baseline exactly the minimum is judged", SignalInterviewPassLow, Counts{2, 8}, Counts{24, 30}, true},
		{"clearly lower, but by 9 points only", SignalInterviewPassLow, Counts{1420, 2000}, Counts{1600, 2000}, false},
		{"clearly lower by exactly 10 points", SignalInterviewPassLow, Counts{1400, 2000}, Counts{1600, 2000}, true},
		{"10 points lower but not statistically clear (small samples)", SignalInterviewPassLow, Counts{14, 20}, Counts{48, 60}, false},
		{"the direction matters: a higher pass rate is no signal", SignalInterviewPassLow, Counts{18, 20}, Counts{100, 200}, false},
		{"a big difference on ten people is still only noise", SignalInterviewPassLow, Counts{5, 10}, Counts{42, 60}, false},
		{"no-shows twice as frequent", SignalNoShowHigh, Counts{6, 20}, Counts{30, 200}, true},
		{"fewer no-shows is good news", SignalNoShowHigh, Counts{0, 20}, Counts{60, 200}, false},
		{"offer acceptance falls", SignalOfferAcceptLow, Counts{3, 10}, Counts{70, 100}, true},
		{"nobody ever fails: no variance, no signal", SignalInterviewPassLow, Counts{10, 10}, Counts{40, 40}, false},
		{"nobody ever passes", SignalInterviewPassLow, Counts{0, 10}, Counts{0, 40}, false},
		{"counts that cannot be a rate are ignored", SignalInterviewPassLow, Counts{12, 10}, Counts{40, 40}, false},
	}
	for _, c := range cases {
		s, ok := DetectRateSignal(c.code, c.cur, c.base)
		if ok != c.want {
			t.Errorf("%s: got signal %v (%+v), want %v", c.name, ok, s, c.want)
			continue
		}
		if ok && (s.Code != c.code || s.CurN != c.cur.Den || s.BaseN != c.base.Den) {
			t.Errorf("%s: the signal carries its code and the people counted: %+v", c.name, s)
		}
	}
	s, _ := DetectRateSignal(SignalInterviewPassLow, Counts{8, 20}, Counts{160, 200})
	if s.Cur != 40 || s.Base != 80 {
		t.Errorf("the signal carries the two rates in percent: %+v", s)
	}
}

func TestDetectIntakeDrop(t *testing.T) {
	cases := []struct {
		name            string
		cur, total, per int
		want            bool
	}{
		{"half the usual", 10, 160, 8, true}, // mean 20, 20-2*4.47 = 11.06, 70% = 14
		{"a little under the usual", 17, 160, 8, false},
		{"under 70% but within two deviations", 12, 160, 8, false}, // 12 >= 11.06
		{"just under both limits", 11, 160, 8, true},
		{"nothing at all", 0, 160, 8, true},
		{"a thin baseline says nothing", 0, 39, 8, false}, // mean 4.875 < 5
		{"a baseline just thick enough", 0, 40, 8, true},  // mean 5: 5-2*2.236 = 0.53 -> 0 is below
		{"no periods", 0, 100, 0, false},
		{"more than usual", 40, 160, 8, false},
	}
	for _, c := range cases {
		s, ok := DetectIntakeDrop(c.cur, c.total, c.per)
		if ok != c.want {
			t.Errorf("%s: got %v %+v, want %v", c.name, ok, s, c.want)
		}
		if ok && (s.Code != SignalIntakeDrop || s.Cur != float64(c.cur) || s.CurN != 0 || s.BaseN != 0) {
			t.Errorf("%s: %+v", c.name, s)
		}
	}
	if s, _ := DetectIntakeDrop(10, 164, 8); s.Base != 20.5 {
		t.Errorf("the baseline is the mean of an earlier period: %+v", s)
	}
}

func TestDetectSignalsSortedAndEmptyIsNotNil(t *testing.T) {
	if got := detectSignals(eventCounts{}, eventCounts{}); got == nil || len(got) != 0 {
		t.Fatalf("no signal is an empty list (the JSON is []), got %#v", got)
	}
	cur := eventCounts{Intake: 2, IvPass: 3, IvFail: 12, IvNoShow: 9, OfferAccepted: 1, OfferDeclined: 9}
	base := eventCounts{Intake: 160, IvPass: 150, IvFail: 50, IvNoShow: 10, OfferAccepted: 80, OfferDeclined: 20}
	got := detectSignals(cur, base)
	var codes []string
	for _, s := range got {
		codes = append(codes, s.Code)
	}
	want := []string{SignalIntakeDrop, SignalInterviewPassLow, SignalNoShowHigh, SignalOfferAcceptLow}
	if len(codes) != len(want) {
		t.Fatalf("%v", codes)
	}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("sorted by code: %v", codes)
		}
	}
}
