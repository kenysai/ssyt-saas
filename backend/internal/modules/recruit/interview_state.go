package recruit

import "fmt"

// The interview rules, as pure functions (no I/O). The candidate's status is still written only by
// Service.applyStatusChange; these functions say which StatusChange an interview event asks for.

// InterviewResult is how one interview went (interviews.result; the database restricts it to these five).
type InterviewResult string

const (
	ResultPending InterviewResult = "待面试"
	ResultPass    InterviewResult = "通过"
	ResultFail    InterviewResult = "未通过"
	ResultNoShow  InterviewResult = "爽约"
	ResultHold    InterviewResult = "待定"
)

// Valid reports whether r is one of the five results.
func (r InterviewResult) Valid() bool {
	switch r {
	case ResultPending, ResultPass, ResultFail, ResultNoShow, ResultHold:
		return true
	}
	return false
}

// AdvanceTo is where a passed interview sends the candidate (the HR's choice when entering a result).
type AdvanceTo string

const (
	AdvanceNextRound    AdvanceTo = "next_round"    // keep going: status 面试中
	AdvancePendingOffer AdvanceTo = "pending_offer" // straight to 待录用
	AdvanceKeep         AdvanceTo = "keep"          // leave the status to the HR
)

// Valid reports whether a is one of the three destinations.
func (a AdvanceTo) Valid() bool {
	return a == AdvanceNextRound || a == AdvancePendingOffer || a == AdvanceKeep
}

// OnInterviewScheduled is the status change of scheduling an interview: 待审 and 待约面 become 面试中, every
// other status stays.
func OnInterviewScheduled(cur Status) (StatusChange, bool) {
	if cur == StatusReview || cur == StatusShortlisted {
		return StatusChange{To: StatusInterview}, true
	}
	return StatusChange{}, false
}

// OnInterviewResult is the status change of an interview result, the way rims' _maybe_auto_advance does it:
//
//   - 未通过 rejects the candidate whatever the destination (reason 面试未通过, note 第N轮面试未通过); a candidate
//     that is rejected already is returned as well, so that applyStatusChange only refreshes the reason;
//   - 通过 follows the destination: keep changes nothing, pending_offer is 待录用, next_round is 面试中 from
//     whatever status the candidate is in (rims does it so, 待录用 and 已入职 included);
//   - 待面试, 爽约 and 待定 change nothing.
func OnInterviewResult(cur Status, res InterviewResult, adv AdvanceTo, round int) (StatusChange, bool) {
	switch res {
	case ResultFail:
		return StatusChange{To: StatusRejected, Rejection: &Rejection{
			Reason: "面试未通过",
			Note:   fmt.Sprintf("第%d轮面试未通过", round),
		}}, true
	case ResultPass:
		switch adv {
		case AdvanceKeep:
			return StatusChange{}, false
		case AdvancePendingOffer:
			return StatusChange{To: StatusPendingOffer}, true
		default:
			return StatusChange{To: StatusInterview}, true
		}
	}
	return StatusChange{}, false
}
