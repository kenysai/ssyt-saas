package recruit

import "testing"

var allInterviewResults = []InterviewResult{ResultPending, ResultPass, ResultFail, ResultNoShow, ResultHold}

func TestInterviewResultAndAdvanceValues(t *testing.T) {
	for _, r := range allInterviewResults {
		if !r.Valid() {
			t.Errorf("%s must be valid", r)
		}
	}
	for _, r := range []InterviewResult{"", "保留", "pass", " 通过"} {
		if r.Valid() {
			t.Errorf("%q must not be valid", r)
		}
	}
	for _, a := range []AdvanceTo{AdvanceNextRound, AdvancePendingOffer, AdvanceKeep} {
		if !a.Valid() {
			t.Errorf("%s must be valid", a)
		}
	}
	for _, a := range []AdvanceTo{"", "next", "offer", "NEXT_ROUND"} {
		if a.Valid() {
			t.Errorf("%q must not be valid", a)
		}
	}
}

func TestOnInterviewScheduled(t *testing.T) {
	for _, cur := range AllStatuses {
		ch, ok := OnInterviewScheduled(cur)
		moves := cur == StatusReview || cur == StatusShortlisted
		if ok != moves {
			t.Errorf("%s: moves=%v, want %v", cur, ok, moves)
		}
		if ok && (ch.To != StatusInterview || ch.Rejection != nil) {
			t.Errorf("%s: %+v", cur, ch)
		}
	}
}

// The whole truth table of OnInterviewResult: every status, result and destination.
func TestOnInterviewResult(t *testing.T) {
	for _, cur := range AllStatuses {
		for _, res := range allInterviewResults {
			for _, adv := range []AdvanceTo{AdvanceNextRound, AdvancePendingOffer, AdvanceKeep} {
				ch, ok := OnInterviewResult(cur, res, adv, 3)
				var wantTo Status
				switch {
				case res == ResultFail:
					wantTo = StatusRejected // whatever the destination, and from 淘汰 as well (the reason is refreshed)
				case res == ResultPass && adv == AdvancePendingOffer:
					wantTo = StatusPendingOffer
				case res == ResultPass && adv == AdvanceNextRound:
					wantTo = StatusInterview // from any status, 待录用 and 已入职 included (rims does so)
				}
				if (wantTo != "") != ok {
					t.Errorf("%s/%s/%s: ok=%v, want a change to %q", cur, res, adv, ok, wantTo)
					continue
				}
				if ok && ch.To != wantTo {
					t.Errorf("%s/%s/%s: to %s, want %s", cur, res, adv, ch.To, wantTo)
				}
				if res == ResultFail && ok {
					if ch.Rejection == nil || ch.Rejection.Reason != "面试未通过" || ch.Rejection.Note != "第3轮面试未通过" {
						t.Errorf("%s: rejection %+v", cur, ch.Rejection)
					}
				} else if ch.Rejection != nil {
					t.Errorf("%s/%s/%s: only a rejection carries a reason", cur, res, adv)
				}
			}
		}
	}
}
