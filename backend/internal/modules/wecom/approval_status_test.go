package wecom

import (
	"errors"
	"testing"
)

func TestMapSpStatus(t *testing.T) {
	cases := map[int]ApprovalStatus{
		1: ApprovalStatusPending,
		2: ApprovalStatusApproved,
		3: ApprovalStatusRejected,
		4: ApprovalStatusCancelled,
		6: ApprovalStatusCancelled,
	}
	for sp, want := range cases {
		got, err := mapSpStatus(sp)
		if err != nil || got != want {
			t.Errorf("mapSpStatus(%d) = %q, %v; want %q", sp, got, err, want)
		}
	}
	for _, sp := range []int{7, 10, 99} {
		if _, err := mapSpStatus(sp); !errors.Is(err, ErrUnknownApprovalStatus) {
			t.Errorf("mapSpStatus(%d) err = %v; want ErrUnknownApprovalStatus", sp, err)
		}
	}
}

func TestApprovedCanBeRevokedButNotReopened(t *testing.T) {
	if !approvalTransitionNeeded(ApprovalStatusApproved, ApprovalStatusCancelled) {
		t.Error("approved -> cancelled (revoked after approval) must apply")
	}
	if approvalTransitionNeeded(ApprovalStatusCancelled, ApprovalStatusPending) {
		t.Error("late pending must not reopen a final approval")
	}
	if approvalTransitionNeeded(ApprovalStatusCancelled, ApprovalStatusCancelled) {
		t.Error("duplicate delivery must be a no-op")
	}
}
