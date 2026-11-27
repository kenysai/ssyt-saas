package recruit

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// OfferStatus is where an offer stands. The values are the words the product shows and the database stores
// (CHECK on offers.status).
type OfferStatus string

const (
	OfferDraft     OfferStatus = "草稿"
	OfferSent      OfferStatus = "已发出"
	OfferAccepted  OfferStatus = "已接受"
	OfferRejected  OfferStatus = "已拒绝"
	OfferExpired   OfferStatus = "已过期" // kept as a value; nothing sets it (a link expires, the offer does not)
	OfferWithdrawn OfferStatus = "已撤回"
	OfferVoided    OfferStatus = "已作废" // accepted, then voided: the candidate was rejected and never joined
)

// OfferStatuses are all the statuses an offer can stand in.
var OfferStatuses = []OfferStatus{OfferDraft, OfferSent, OfferAccepted, OfferRejected, OfferExpired, OfferWithdrawn, OfferVoided}

// ValidOfferStatus says whether s is one of them.
func ValidOfferStatus(s string) bool {
	for _, v := range OfferStatuses {
		if string(v) == s {
			return true
		}
	}
	return false
}

// OfferAction is something done to an offer.
type OfferAction string

const (
	OfferEdit             OfferAction = "edit"
	OfferDelete           OfferAction = "delete"
	OfferSend             OfferAction = "send"
	OfferWithdraw         OfferAction = "withdraw"
	OfferGenerateLink     OfferAction = "generate_link"
	OfferHRAccept         OfferAction = "hr_accept"
	OfferHRReject         OfferAction = "hr_reject"
	OfferCandidateAccept  OfferAction = "candidate_accept"
	OfferCandidateDecline OfferAction = "candidate_decline"
	// OfferVoid is written by the recruitment service, not by an offer endpoint: a candidate rejected by hand
	// after accepting has not joined, so the accepted offer is voided with the rejection.
	OfferVoid OfferAction = "void"
)

// offerRules is the state machine: the statuses an action may start from, the status it ends in (the same one
// for actions that do not move the offer) and the error when the offer is in another status.
var offerRules = map[OfferAction]struct {
	from []OfferStatus
	to   OfferStatus
	err  error
}{
	OfferEdit:             {[]OfferStatus{OfferDraft}, OfferDraft, ErrOfferNotDraftEdit},
	OfferDelete:           {[]OfferStatus{OfferDraft}, "", ErrOfferNotDraftDelete}, // the offer is gone afterwards
	OfferSend:             {[]OfferStatus{OfferDraft}, OfferSent, ErrOfferSendConflict},
	OfferWithdraw:         {[]OfferStatus{OfferDraft, OfferSent}, OfferWithdrawn, ErrOfferWithdrawNotAllowed},
	OfferGenerateLink:     {[]OfferStatus{OfferSent}, OfferSent, ErrOfferLinkNotSent},
	OfferHRAccept:         {[]OfferStatus{OfferSent}, OfferAccepted, ErrOfferAcceptNotSent},
	OfferHRReject:         {[]OfferStatus{OfferSent}, OfferRejected, ErrOfferRejectNotSent},
	OfferCandidateAccept:  {[]OfferStatus{OfferSent}, OfferAccepted, ErrOfferLinkNotAcceptable},
	OfferCandidateDecline: {[]OfferStatus{OfferSent}, OfferRejected, ErrOfferLinkNotDeclinable},
	OfferVoid:             {[]OfferStatus{OfferAccepted}, OfferVoided, ErrOfferVoidNotAccepted},
}

// OfferTransition says what status an offer in cur ends in after action, or why it may not (the error is the one
// the API answers with). Accepted, rejected, withdrawn and expired offers are final: nothing moves them.
// Deleting returns "" as the status: the offer no longer exists.
func OfferTransition(cur OfferStatus, action OfferAction) (OfferStatus, error) {
	r, ok := offerRules[action]
	if !ok {
		return cur, errors.New("unknown offer action")
	}
	for _, f := range r.from {
		if cur == f {
			return r.to, nil
		}
	}
	return cur, r.err
}

// Valid reports whether s is one of the seven statuses.
func (s OfferStatus) Valid() bool {
	switch s {
	case OfferDraft, OfferSent, OfferAccepted, OfferRejected, OfferExpired, OfferWithdrawn, OfferVoided:
		return true
	}
	return false
}

// What the candidate's own status does when an offer is decided (the StatusChange goes to applyStatus).
const declinedByCandidateReason = "候选人婉拒Offer"

// offerKeepsStatus says an offer decision leaves the candidate's status alone: someone already 已入职 or 淘汰
// (set by hand after the offer went out) is not moved backwards, and a rejection reason is not overwritten.
func offerKeepsStatus(st Status) bool { return st == StatusOnboarded || st == StatusRejected }

// OnOfferAccepted is the candidate's status change when an offer is accepted, by HR or by the candidate: 待入职.
// Moving to 已入职 stays manual.
func OnOfferAccepted() StatusChange { return StatusChange{To: StatusPendingOnboard} }

// OnOfferDeclinedByCandidate is the status change when the candidate declines through the link: 淘汰 with the
// reason 候选人婉拒Offer; the note is what the candidate gave as the reason, else their note.
func OnOfferDeclinedByCandidate(reason, note string) StatusChange {
	n := strings.TrimSpace(reason)
	if n == "" {
		n = strings.TrimSpace(note)
	}
	return StatusChange{To: StatusRejected, Rejection: &Rejection{Reason: declinedByCandidateReason, Note: n}}
}

// OnOfferRejectedByHR is the status change when HR records that the candidate refused an offer: none (nil) unless
// moveToRejected, which moves the candidate to 淘汰 with a required reason of at most 64 characters (and a note of
// at most 500). The reason is also what the offer itself keeps, so its length is checked either way.
func OnOfferRejectedByHR(moveToRejected bool, reason, note string) (*StatusChange, error) {
	reason, note = strings.TrimSpace(reason), strings.TrimSpace(note)
	if utf8.RuneCountInString(reason) > maxRejectionReasonLen {
		return nil, ErrRejectReasonTooLong
	}
	if utf8.RuneCountInString(note) > maxRejectionNoteLen {
		return nil, ErrRejectNoteTooLong
	}
	if !moveToRejected {
		return nil, nil
	}
	if reason == "" {
		return nil, ErrOfferRejectReasonRequired
	}
	return &StatusChange{To: StatusRejected, Rejection: &Rejection{Reason: reason, Note: note}}, nil
}
