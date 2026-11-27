package recruit

import (
	"errors"
	"strings"
	"testing"
)

var allOfferStatuses = []OfferStatus{OfferDraft, OfferSent, OfferAccepted, OfferRejected, OfferExpired, OfferWithdrawn, OfferVoided}

// Every status against every action: the whole table, so a new status or action cannot slip in unclassified.
func TestOfferTransitionTable(t *testing.T) {
	type key struct {
		from   OfferStatus
		action OfferAction
	}
	// the transitions that are allowed, and where they lead; everything else must be refused with the action's error
	allowed := map[key]OfferStatus{
		{OfferDraft, OfferEdit}:            OfferDraft,
		{OfferDraft, OfferDelete}:          "",
		{OfferDraft, OfferSend}:            OfferSent,
		{OfferDraft, OfferWithdraw}:        OfferWithdrawn,
		{OfferSent, OfferWithdraw}:         OfferWithdrawn,
		{OfferSent, OfferGenerateLink}:     OfferSent,
		{OfferSent, OfferHRAccept}:         OfferAccepted,
		{OfferSent, OfferHRReject}:         OfferRejected,
		{OfferSent, OfferCandidateAccept}:  OfferAccepted,
		{OfferSent, OfferCandidateDecline}: OfferRejected,
		{OfferAccepted, OfferVoid}:         OfferVoided,
	}
	refusal := map[OfferAction]error{
		OfferEdit:             ErrOfferNotDraftEdit,
		OfferDelete:           ErrOfferNotDraftDelete,
		OfferSend:             ErrOfferSendConflict,
		OfferWithdraw:         ErrOfferWithdrawNotAllowed,
		OfferGenerateLink:     ErrOfferLinkNotSent,
		OfferHRAccept:         ErrOfferAcceptNotSent,
		OfferHRReject:         ErrOfferRejectNotSent,
		OfferCandidateAccept:  ErrOfferLinkNotAcceptable,
		OfferCandidateDecline: ErrOfferLinkNotDeclinable,
		OfferVoid:             ErrOfferVoidNotAccepted,
	}
	if len(refusal) != len(offerRules) {
		t.Fatalf("the table covers %d actions, the rules have %d", len(refusal), len(offerRules))
	}
	for _, from := range allOfferStatuses {
		for action, errWant := range refusal {
			got, err := OfferTransition(from, action)
			if to, ok := allowed[key{from, action}]; ok {
				if err != nil || got != to {
					t.Errorf("%s + %s: got %q, %v; want %q", from, action, got, err, to)
				}
				continue
			}
			if !errors.Is(err, errWant) || got != from {
				t.Errorf("%s + %s: got %q, %v; want %q refused with %v", from, action, got, err, from, errWant)
			}
		}
	}
	if _, err := OfferTransition(OfferDraft, "explode"); err == nil {
		t.Error("an unknown action must be refused")
	}
}

// The final statuses never move. 已接受 is not final any more: a rejected candidate's accepted offer is voided.
func TestOfferFinalStatusesAreFinal(t *testing.T) {
	for _, from := range []OfferStatus{OfferRejected, OfferExpired, OfferWithdrawn, OfferVoided} {
		for action := range offerRules {
			if _, err := OfferTransition(from, action); err == nil {
				t.Errorf("%s must not allow %s", from, action)
			}
		}
	}
	if to, err := OfferTransition(OfferAccepted, OfferVoid); err != nil || to != OfferVoided {
		t.Fatalf("an accepted offer is voided: %q %v", to, err)
	}
}

func TestOfferStatusValid(t *testing.T) {
	for _, s := range allOfferStatuses {
		if !s.Valid() {
			t.Errorf("%s", s)
		}
	}
	if OfferStatus("乱写").Valid() || OfferStatus("").Valid() {
		t.Error("unknown statuses are not valid")
	}
}

func TestOnOfferAccepted(t *testing.T) {
	if ch := OnOfferAccepted(); ch.To != StatusPendingOnboard || ch.Rejection != nil {
		t.Fatalf("%+v", ch)
	}
}

func TestOnOfferDeclinedByCandidate(t *testing.T) {
	cases := []struct{ reason, note, wantNote string }{
		{"薪资差距", "补充", "薪资差距"}, // the reason wins
		{"  ", " 只有备注 ", "只有备注"},
		{"", "", ""},
	}
	for _, c := range cases {
		ch := OnOfferDeclinedByCandidate(c.reason, c.note)
		if ch.To != StatusRejected || ch.Rejection == nil || ch.Rejection.Reason != "候选人婉拒Offer" || ch.Rejection.Note != c.wantNote {
			t.Errorf("%q/%q: %+v %+v", c.reason, c.note, ch, ch.Rejection)
		}
	}
}

func TestOnOfferRejectedByHR(t *testing.T) {
	long := func(n int) string { return strings.Repeat("字", n) }
	// not moving the candidate: no status change at all
	if ch, err := OnOfferRejectedByHR(false, "", ""); ch != nil || err != nil {
		t.Errorf("no move: %+v %v", ch, err)
	}
	if ch, err := OnOfferRejectedByHR(false, "薪资", "x"); ch != nil || err != nil {
		t.Errorf("no move with a reason: %+v %v", ch, err)
	}
	// moving needs a reason
	for _, r := range []string{"", "   "} {
		if _, err := OnOfferRejectedByHR(true, r, "note"); !errors.Is(err, ErrOfferRejectReasonRequired) {
			t.Errorf("reason %q: %v", r, err)
		}
	}
	ch, err := OnOfferRejectedByHR(true, " 薪资 ", " 备注 ")
	if err != nil || ch == nil || ch.To != StatusRejected || ch.Rejection.Reason != "薪资" || ch.Rejection.Note != "备注" {
		t.Errorf("move: %+v %v", ch, err)
	}
	if ch, err := OnOfferRejectedByHR(true, "薪资", ""); err != nil || ch.Rejection.Note != "" {
		t.Errorf("move without a note: %+v %v", ch, err)
	}
	// limits, whether or not the candidate moves (the offer keeps the reason in a VARCHAR(64))
	for _, move := range []bool{false, true} {
		if _, err := OnOfferRejectedByHR(move, long(65), ""); !errors.Is(err, ErrRejectReasonTooLong) {
			t.Errorf("long reason, move=%v: %v", move, err)
		}
		if _, err := OnOfferRejectedByHR(move, "薪资", long(501)); !errors.Is(err, ErrRejectNoteTooLong) {
			t.Errorf("long note, move=%v: %v", move, err)
		}
		if _, err := OnOfferRejectedByHR(move, long(64), long(500)); err != nil {
			t.Errorf("limits, move=%v: %v", move, err)
		}
	}
}

func TestOfferErrorSpecsAreMergedWithoutClashes(t *testing.T) {
	codes := map[string]error{}
	for err, spec := range errorSpecs {
		if other, dup := codes[spec.code]; dup {
			t.Errorf("code %s is used for both %v and %v", spec.code, other, err)
		}
		codes[spec.code] = err
		if !strings.HasPrefix(spec.code, "RECRUIT_") {
			t.Errorf("%s is not a RECRUIT_ code", spec.code)
		}
	}
	for err := range offerErrorSpecs {
		if _, ok := errorSpecs[err]; !ok {
			t.Errorf("%v was not merged into errorSpecs", err)
		}
	}
}
