package recruit

import (
	"strings"
	"unicode/utf8"
)

// The candidate state machine, as pure functions (no I/O). Candidate.current_status is written in exactly one
// place, Service.applyStatusChange, which takes the StatusChange these functions produce.
//
// Implemented now: manual status changes, moving to the talent pool, re-recommending / activating.
// The interview and offer transitions come with those milestones:
//
//	OnInterviewScheduled(cur)                        待审/待约面 -> 面试中, otherwise unchanged
//	OnInterviewResult(cur, res, advance, round)      未通过 -> 淘汰 (reason 面试未通过, note 第N轮面试未通过);
//	                                                 通过 -> by advance: keep / pending_offer -> 待录用 / next_round
//	                                                 (default) -> 面试中, never beyond 面试中; others unchanged
//	OnOfferAccepted()                                -> 待入职
//	OnOfferDeclinedByCandidate()                     -> 淘汰 (reason 候选人婉拒Offer)
//	OnOfferRejectedByHR(moveToRejected, reason, note) unchanged, or -> 淘汰 with a non-empty reason
//
// Moving to 已入职 has no automatic path: it is manual only. A manual move to 淘汰 also voids the offers the
// candidate had accepted (Service.ChangeStatus): they did not join, so an accepted offer must not stay accepted.

// Rejection is why a candidate was rejected.
type Rejection struct {
	Reason string
	Note   string
}

// StatusChange is a move to a status. Rejection is set exactly when To is 淘汰; leaving 淘汰 clears the
// rejection audit fields (the database enforces "rejected <=> has a reason").
type StatusChange struct {
	To        Status
	Rejection *Rejection
}

// ManualStatus validates a manual status change (any status to any status, no transition rules). Rejecting
// needs a non-empty reason of at most 64 characters and a note of at most 500. For any other target the
// rejection input is ignored.
func ManualStatus(to Status, rej *Rejection) (StatusChange, error) {
	if !to.Valid() {
		return StatusChange{}, ErrInvalidStatus
	}
	if to != StatusRejected {
		return StatusChange{To: to}, nil
	}
	if rej == nil || strings.TrimSpace(rej.Reason) == "" {
		return StatusChange{}, ErrRejectReasonRequired
	}
	reason, note := strings.TrimSpace(rej.Reason), strings.TrimSpace(rej.Note)
	if utf8.RuneCountInString(reason) > maxRejectionReasonLen {
		return StatusChange{}, ErrRejectReasonTooLong
	}
	if utf8.RuneCountInString(note) > maxRejectionNoteLen {
		return StatusChange{}, ErrRejectNoteTooLong
	}
	return StatusChange{To: to, Rejection: &Rejection{Reason: reason, Note: note}}, nil
}

// PoolInput is what the user enters when moving a candidate to the talent pool.
type PoolInput struct {
	Reason    string
	Direction string
	Tags      []string
	Note      string
}

// PoolPatch is the cleaned input. Empty strings are stored as NULL; the status is not touched.
type PoolPatch struct {
	Reason    *string
	Direction *string
	Tags      []string
	Note      *string
}

const (
	maxPoolReasonLen    = 64
	maxPoolDirectionLen = 32
	maxPoolTagLen       = 32
	maxPoolTags         = 20
	maxPoolNoteLen      = 2000
)

// ToPool validates moving a candidate that is in scope to the talent pool. A candidate that is waiting to join
// or has joined (待入职, 已入职) cannot go: it would leave the vacancy's hired count, and one with an accepted
// offer would be both hired and reserved.
func ToPool(scope Scope, status Status, in PoolInput) (PoolPatch, error) {
	if scope == ScopePool {
		return PoolPatch{}, ErrAlreadyInPool
	}
	if status == StatusPendingOnboard || status == StatusOnboarded {
		return PoolPatch{}, ErrPoolStatusBlocked
	}
	return cleanPool(in)
}

// cleanPool validates and cleans the pool fields (the same rules when entering the pool and when editing them).
func cleanPool(in PoolInput) (PoolPatch, error) {
	reason, direction, note := strings.TrimSpace(in.Reason), strings.TrimSpace(in.Direction), strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(reason) > maxPoolReasonLen {
		return PoolPatch{}, tooLong("reason", maxPoolReasonLen, "储备原因不能超过 64 个字符")
	}
	if utf8.RuneCountInString(direction) > maxPoolDirectionLen {
		return PoolPatch{}, tooLong("direction", maxPoolDirectionLen, "储备方向不能超过 32 个字符")
	}
	if utf8.RuneCountInString(note) > maxPoolNoteLen {
		return PoolPatch{}, tooLong("note", maxPoolNoteLen, "备注不能超过 2000 个字符")
	}
	tags := make([]string, 0, len(in.Tags))
	seen := map[string]bool{}
	for _, t := range in.Tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		if utf8.RuneCountInString(t) > maxPoolTagLen {
			return PoolPatch{}, tooLong("tags", maxPoolTagLen, "单个标签不能超过 32 个字符")
		}
		seen[t] = true
		tags = append(tags, t)
	}
	if len(tags) > maxPoolTags {
		return PoolPatch{}, invalid("tags", "标签不能超过 20 个")
	}
	return PoolPatch{Reason: nilIfEmpty(reason), Direction: nilIfEmpty(direction), Tags: tags, Note: nilIfEmpty(note)}, nil
}

// CanRecommend checks that a candidate may be recommended to targetJobID. Only rejected candidates and talent
// pool candidates qualify; a candidate that still hangs on a vacancy cannot be sent to the same one (a pool
// candidate has no vacancy, so there is nothing to compare). fromPool says whether it is an activation.
func CanRecommend(scope Scope, status Status, currentJobID *int, targetJobID int) (fromPool bool, err error) {
	fromPool = scope == ScopePool
	if !fromPool && status != StatusRejected {
		return false, ErrRecommendNotAllowed
	}
	if currentJobID != nil && *currentJobID == targetJobID {
		return false, ErrSameJob
	}
	return fromPool, nil
}

// RecommendPatch is what recommending does to a candidate: hang it on the target vacancy, start over at 待审,
// and when it comes from the talent pool, leave the pool.
type RecommendPatch struct {
	JobID     int
	Status    StatusChange
	LeavePool bool
}

// Recommend builds the patch for a recommendation or an activation. The new status is 待审, so a candidate that
// was rejected loses its rejection fields (reason, note, time, who): the schema's chk_candidates_rejection
// ties them to the status 淘汰. This is on purpose; the reason stays in the status-change event that recorded
// the rejection.
func Recommend(fromPool bool, targetJobID int) RecommendPatch {
	return RecommendPatch{JobID: targetJobID, Status: StatusChange{To: StatusReview}, LeavePool: fromPool}
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
