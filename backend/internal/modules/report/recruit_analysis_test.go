package report

import (
	"fmt"
	"testing"
	"time"
)

func tp(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestCycleSegments(t *testing.T) {
	rows := []cycleRow{
		// every step in order: 2, 4, 2, 3 days; the total at least 1 day
		{created: *tp(2026, 6, 1), onboarded: *tp(2026, 6, 12), interview: tp(2026, 6, 3), sent: tp(2026, 6, 7), accepted: tp(2026, 6, 9)},
		// hired the day they entered, nothing else on record: the total is 1, no step
		{created: *tp(2026, 6, 5), onboarded: *tp(2026, 6, 5)},
		// the interview is dated before the entry (an imported or back-dated record): that step is left out, the rest stays
		{created: *tp(2026, 6, 5), onboarded: *tp(2026, 6, 10), interview: tp(2026, 6, 4), sent: tp(2026, 6, 6), accepted: tp(2026, 6, 7)},
		// the offer was sent before the interview happened: the step interview -> offer is left out
		{created: *tp(2026, 6, 1), onboarded: *tp(2026, 6, 6), interview: tp(2026, 6, 4), sent: tp(2026, 6, 3), accepted: tp(2026, 6, 4)},
	}
	total, segs := cycleSegments(rows)
	if fmt.Sprint(total) != "[11 1 5 5]" {
		t.Errorf("totals %v", total)
	}
	want := map[string]string{
		SegIntakeToInterview: "[2 3]",   // rows 1 and 4 (the negative one is out)
		SegInterviewToOffer:  "[4 2]",   // rows 1 and 3 (row 4 is negative)
		SegOfferToAccept:     "[2 1 1]", // rows 1, 3, 4
		SegAcceptToOnboard:   "[3 3 2]", // rows 1, 3, 4
	}
	for k, w := range want {
		if got := fmt.Sprint(segs[k]); got != w {
			t.Errorf("%s: %s, want %s", k, got, w)
		}
	}
	stats := segmentStats(segs)
	if len(stats) != 4 || stats[0].Key != SegIntakeToInterview || stats[3].Key != SegAcceptToOnboard {
		t.Errorf("four steps in the order of the way: %+v", stats)
	}
	if empty := segmentStats(nil); len(empty) != 4 || empty[0].N != 0 {
		t.Errorf("no data: four steps with no people: %+v", empty)
	}
}

func TestGroupSources(t *testing.T) {
	var all []SourceRow
	for i := 1; i <= 20; i++ {
		all = append(all, SourceRow{Source: fmt.Sprintf("S%02d", i), Kind: SourceNamed, Intake: 1, Onboarded: i % 2})
	}
	all = append(all, SourceRow{Source: "Big", Kind: SourceNamed, Intake: 10, Interview: 5, Offer: 3, Onboarded: 2})
	all = append(all, SourceRow{Source: "", Kind: SourceUnfilled, Intake: 1})
	got := groupSources(all)
	if len(got) != 16 {
		t.Fatalf("15 channels and the rest: %d rows", len(got))
	}
	if got[0].Source != "Big" || *got[0].RatePct != 20 {
		t.Errorf("the biggest first, with its rate: %+v", got[0])
	}
	if got[1].Kind != SourceUnfilled || got[2].Source != "S01" { // ties by name; the empty text sorts first
		t.Errorf("ties by name: %+v %+v", got[1], got[2])
	}
	if got[14].Source != "S13" {
		t.Errorf("the 15th channel is S13 (the unfilled one is one of the first 15): %+v", got[14])
	}
	other := got[15]
	if other.Kind != SourceOther || other.Intake != 7 || other.Source != "" { // S14..S20
		t.Errorf("the rest: %+v", other)
	}
	if other.Onboarded != 3 { // S15, S17, S19... S14..S20 odd numbers: 15, 17, 19
		t.Errorf("the rest is summed in every column: %+v", other)
	}
	if few := groupSources([]SourceRow{{Source: "a", Intake: 1}}); len(few) != 1 || few[0].Kind == SourceOther {
		t.Errorf("no 'other' row when there is nothing to merge: %+v", few)
	}
	if none := groupSources(nil); none == nil || len(none) != 0 {
		t.Errorf("no channels is []: %v", none)
	}
}
