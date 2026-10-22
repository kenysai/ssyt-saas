//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// round_number is capped at 100: a number that does not fit the column used to be a 500, and so did the default
// round once a candidate held the largest value (MAX + 1 overflowed).
func TestInterviewRoundNumberIsBounded(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Rounds", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	field := map[string]any{"field": "round_number"}

	for _, bad := range []any{101, 3000000000, 99999999999} {
		wantCoded(t, env.Do(t, recA, "POST", ipath(cid, ""), interviewBody(map[string]any{"round_number": bad})), 400, "RECRUIT_FIELD_INVALID", field)
		wantCoded(t, env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"round_number": bad}), 400, "RECRUIT_FIELD_INVALID", field)
	}
	if interviewCount(t, env, cid) != 1 || istr(t, env, iid, "round_number") != "1" {
		t.Error("a refused round number changed something")
	}
	want(t, env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"round_number": 100}), 200)
	want(t, env.Do(t, recA, "POST", ipath(cid, ""), interviewBody(map[string]any{"round_number": 100})), 201)

	// a row that holds the largest integer (only possible outside the API): the default round is a 400, not a 500
	big := candidateIn(t, env, "Rounds big", "面试中", 0)
	env.Exec(t, `INSERT INTO interviews (candidate_id, round_number, appointment_time, interviewer_name, result, recorded_by_user_id)
		VALUES ($1, 2147483647, now(), 'x', '待面试', 't-rec-a')`, big)
	wantCoded(t, env.Do(t, recA, "POST", ipath(big, ""), interviewBody(nil)), 400, "RECRUIT_FIELD_INVALID", field)
	if interviewCount(t, env, big) != 1 {
		t.Error("a refused booking stored an interview")
	}
}

// A NUL character cannot be stored by Postgres; it is a 400 (field named), never a 500.
func TestInterviewTextWithNULIsRefused(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Nul", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	nul := "a\x00b"
	for _, c := range []struct{ field, value string }{
		{"interviewer_name", nul}, {"technical_feedback", nul}, {"meeting_platform", nul}, {"meeting_link", "https://x.example/" + nul},
	} {
		f := map[string]any{"field": c.field}
		wantCoded(t, env.Do(t, recA, "POST", ipath(cid, ""), interviewBody(map[string]any{c.field: c.value})), 400, "RECRUIT_FIELD_INVALID", f)
		wantCoded(t, env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{c.field: c.value}), 400, "RECRUIT_FIELD_INVALID", f)
	}
	if interviewCount(t, env, cid) != 1 || istr(t, env, iid, "interviewer_name") != "王成龙" || istr(t, env, iid, "technical_feedback") != "" {
		t.Error("a refused text changed something")
	}
}

// The public submission with a NUL in the comment is a 400 that does not use the link up.
func TestFeedbackSubmitWithNULKeepsTheLink(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "NulFb", "面试中", 0)
	iid, tok := feedbackLink(t, env, cid)
	wantCoded(t, publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment + "\x00"}), 400, "RECRUIT_FIELD_INVALID",
		map[string]any{"field": "technical_feedback"})
	if istr(t, env, iid, "feedback_submitted_at") != "" {
		t.Error("a refused comment used the link up")
	}
	want(t, publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment}), 200)
}
