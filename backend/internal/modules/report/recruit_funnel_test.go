package report

import (
	"strings"
	"testing"
)

func TestFunnelFromCounts(t *testing.T) {
	cases := []struct {
		name  string
		in    [4]int
		count [4]int
		rate  [4]float64
		lost  [4]int
		lpct  [4]float64
	}{
		{"nobody: every rate is 0, nothing divides by zero", [4]int{}, [4]int{}, [4]float64{}, [4]int{}, [4]float64{}},
		{"rims' numbers", [4]int{120, 70, 25, 15}, [4]int{120, 70, 25, 15}, [4]float64{100, 58.3, 20.8, 12.5}, [4]int{0, 50, 45, 10}, [4]float64{0, 41.7, 64.3, 40}},
		{"a level with more people than the one before is no loss", [4]int{10, 2, 5, 5}, [4]int{10, 2, 5, 5}, [4]float64{100, 20, 50, 50}, [4]int{0, 8, 0, 0}, [4]float64{0, 80, 0, 0}},
		{"nobody reaches the second level", [4]int{3, 0, 0, 0}, [4]int{3, 0, 0, 0}, [4]float64{100, 0, 0, 0}, [4]int{0, 3, 0, 0}, [4]float64{0, 100, 0, 0}},
		{"rounding is to one decimal", [4]int{3, 1, 1, 1}, [4]int{3, 1, 1, 1}, [4]float64{100, 33.3, 33.3, 33.3}, [4]int{0, 2, 0, 0}, [4]float64{0, 66.7, 0, 0}},
	}
	for _, c := range cases {
		got := funnelFromCounts(c.in[0], c.in[1], c.in[2], c.in[3])
		if len(got) != 4 {
			t.Fatalf("%s: %d levels", c.name, len(got))
		}
		for i, g := range got {
			if g.Stage != funnelStages[i] || g.Count != c.count[i] || g.RatePct != c.rate[i] || g.Lost != c.lost[i] || g.LostPct != c.lpct[i] {
				t.Errorf("%s: level %d = %+v, want count %d rate %v lost %d (%v%%)", c.name, i, g, c.count[i], c.rate[i], c.lost[i], c.lpct[i])
			}
		}
	}
}

func TestFunnelConditions(t *testing.T) {
	if cond, none := funnelCondition(StageIntake, true); !none || cond == "" {
		t.Error("nobody is lost before the first level")
	}
	if cond, none := funnelCondition(StageIntake, false); none || cond != "TRUE" {
		t.Errorf("everybody reached the first level: %q", cond)
	}
	if _, none := funnelCondition("bogus", false); !none {
		t.Error("an unknown level has nobody")
	}
	for _, stage := range funnelStages[1:] {
		reach, _ := funnelCondition(stage, false)
		lost, _ := funnelCondition(stage, true)
		if reach == lost || !strings.Contains(lost, "NOT") {
			t.Errorf("%s: the loss is not the reaching condition", stage)
		}
	}
	offer, _ := funnelCondition(StageOffer, false)
	for _, must := range []string{"'待录用'", "'待入职'", "'已入职'", "'状态变更'", "'Offer已接受'", "'Offer已发出'"} {
		if !strings.Contains(offer, must) {
			t.Errorf("the offer level must look at %s (accepting an offer writes no status change; sending one needs no 待录用)", must)
		}
	}
	if onb, _ := funnelCondition(StageOnboarded, false); strings.Contains(onb, "Offer已发出") {
		t.Error("an offer that was sent is not an onboarding")
	}
}

func TestValidStage(t *testing.T) {
	for _, s := range funnelStages {
		if !validStage(s) {
			t.Errorf("%s", s)
		}
	}
	if validStage("") || validStage("Intake") || validStage("offer ") {
		t.Error("stages are exact codes")
	}
}
