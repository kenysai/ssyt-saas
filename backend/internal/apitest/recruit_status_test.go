//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestRecruitChangeStatus(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Stat", "13800000010", nil)
	st := func(body map[string]any) *testutil.Resp { return env.Do(t, recA, "POST", cpath(id, "/status"), body) }

	// any status to any status, except 待入职 and 已入职 (see TestRecruitOnboardingNeedsAcceptedOffer and
	// TestRecruitOnboardedNeedsEmployee)
	want(t, st(map[string]any{"status": "待录用"}), 200)
	if cstr(t, env, id, "current_status") != "待录用" {
		t.Fatal("status not written")
	}
	want(t, st(map[string]any{"status": "面试中", "reason": "ignored", "note": "ignored"}), 200)
	if cstr(t, env, id, "rejection_reason") != "" {
		t.Fatal("a reason sent with a non-rejecting status must not be stored")
	}

	// rejecting needs a reason
	wantErr(t, st(map[string]any{"status": "淘汰"}), 400, "RECRUIT_REJECT_REASON_REQUIRED")
	wantErr(t, st(map[string]any{"status": "淘汰", "reason": "   "}), 400, "RECRUIT_REJECT_REASON_REQUIRED")
	wantErr(t, st(map[string]any{"status": "淘汰", "reason": strings.Repeat("字", 65)}), 400, "RECRUIT_REJECT_REASON_TOO_LONG")
	wantErr(t, st(map[string]any{"status": "淘汰", "reason": "薪资差距", "note": strings.Repeat("a", 501)}), 400, "RECRUIT_REJECT_NOTE_TOO_LONG")
	wantErr(t, st(map[string]any{"status": "不存在"}), 400, "RECRUIT_INVALID_STATUS")
	wantErr(t, st(map[string]any{}), 400, "RECRUIT_INVALID_STATUS")
	if cstr(t, env, id, "current_status") != "面试中" {
		t.Fatal("a refused change moved the candidate")
	}

	r := st(map[string]any{"status": "淘汰", "reason": "薪资差距", "note": "要价太高"})
	want(t, r, 200)
	d := r.Map(t)
	if d["current_status"] != "淘汰" || d["rejection_reason"] != "薪资差距" || d["rejection_note"] != "要价太高" ||
		d["rejected_by_user_id"] != "t-rec-a" || d["rejected_by_name"] != "Test Recruit A" || d["rejected_at"] == nil {
		t.Fatalf("rejected: %v", d)
	}
	rejectedAt := cstr(t, env, id, "rejected_at")

	// rejecting again refreshes the reason and writes no event
	before := len(events(t, env, id))
	want(t, st(map[string]any{"status": "淘汰", "reason": "技能不匹配"}), 200)
	if cstr(t, env, id, "rejection_reason") != "技能不匹配" || cstr(t, env, id, "rejection_note") != "" {
		t.Fatal("the reason was not refreshed")
	}
	if cstr(t, env, id, "rejected_at") == rejectedAt {
		t.Fatal("rejected_at was not refreshed")
	}
	if len(events(t, env, id)) != before {
		t.Fatal("the same status again wrote an event")
	}

	// leaving 淘汰 clears every rejection field
	want(t, st(map[string]any{"status": "待审"}), 200)
	for _, col := range []string{"rejection_reason", "rejection_note", "rejected_at", "rejected_by_user_id"} {
		if cstr(t, env, id, col) != "" {
			t.Errorf("%s survived leaving 淘汰", col)
		}
	}

	evs := events(t, env, id)
	var statusEvents [][5]string
	for _, e := range evs {
		if e[0] == "状态变更" {
			statusEvents = append(statusEvents, e)
		}
	}
	wantEvents := [][5]string{
		{"状态变更", "", "待审", "待录用", "t-rec-a"},
		{"状态变更", "", "待录用", "面试中", "t-rec-a"},
		{"状态变更", "淘汰原因：薪资差距；备注：要价太高", "面试中", "淘汰", "t-rec-a"},
		{"状态变更", "", "淘汰", "待审", "t-rec-a"},
	}
	if len(statusEvents) != len(wantEvents) {
		t.Fatalf("status events: %v", statusEvents)
	}
	for i, e := range wantEvents {
		if statusEvents[i] != e {
			t.Errorf("status event %d: got %v, want %v", i, statusEvents[i], e)
		}
	}
	wantErr(t, env.Do(t, recA, "POST", cpath(999999, "/status"), map[string]any{"status": "待审"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), "{bad"), 400)
}

func TestRecruitToPool(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "后端", team)
	id := newCandidate(t, env, recA, "Pool Me", "13800000011", map[string]any{"job_id": job})
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "薪资差距"}), 200)

	r := env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{
		"reason": " 待遇 ", "direction": "后端", "tags": []string{"Go", " Go ", "K8s", ""}, "note": "以后再联系",
	})
	want(t, r, 200)
	d := r.Map(t)
	if d["candidate_scope"] != "pool" || d["job_id"] != nil || d["reserve_reason"] != "待遇" || d["reserve_direction"] != "后端" ||
		d["reserve_note"] != "以后再联系" || d["reserved_by_user_id"] != "t-rec-a" || d["reserved_at"] == nil {
		t.Fatalf("pooled: %v", d)
	}
	if tags, _ := d["reserve_tags"].([]any); len(tags) != 2 {
		t.Fatalf("tags: %v", d["reserve_tags"])
	}
	// the status and the rejection are left as they were
	if cstr(t, env, id, "current_status") != "淘汰" || cstr(t, env, id, "rejection_reason") != "薪资差距" {
		t.Fatal("moving to the pool changed the status or rejection")
	}
	evs := events(t, env, id)
	if last := evs[len(evs)-1]; last[0] != "加入储备人才库" || last[1] != "原岗位：后端；原因：待遇；备注：以后再联系" {
		t.Fatalf("pool event: %v", last)
	}
	// it left the default list and is in the pool list
	if n := len(listNames(t, env, recA, "")); n != 0 {
		t.Fatalf("a pooled candidate is still in the pipeline list (%d)", n)
	}
	if got := listNames(t, env, recA, "?scope=pool"); len(got) != 1 {
		t.Fatalf("pool list: %v", got)
	}

	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{}), 400, "RECRUIT_ALREADY_IN_POOL")

	// validation and the empty reason
	other := newCandidate(t, env, recA, "Other", "13800000012", nil)
	wantErr(t, env.Do(t, recA, "POST", cpath(other, "/to-pool"), map[string]any{"reason": strings.Repeat("a", 65)}), 400, "RECRUIT_FIELD_TOO_LONG")
	wantErr(t, env.Do(t, recA, "POST", cpath(other, "/to-pool"), map[string]any{"direction": strings.Repeat("a", 33)}), 400, "RECRUIT_FIELD_TOO_LONG")
	if cstr(t, env, other, "candidate_scope") != "pipeline" {
		t.Fatal("a refused request pooled the candidate")
	}
	want(t, env.Do(t, recA, "POST", cpath(other, "/to-pool"), map[string]any{}), 200)
	evs = events(t, env, other)
	if last := evs[len(evs)-1]; last[1] != "原岗位：（未关联岗位）；原因：未填写" {
		t.Fatalf("empty pool event: %v", last)
	}
	if cstr(t, env, other, "reserve_reason") != "" || cstr(t, env, other, "reserve_tags") != "[]" {
		t.Fatal("empty reason is NULL, empty tags []")
	}

	// a trashed candidate cannot be pooled; a missing one is 404
	trashed := newCandidate(t, env, recA, "Trashed", "13800000013", nil)
	want(t, env.Do(t, recA, "DELETE", cpath(trashed, ""), nil), 204)
	wantErr(t, env.Do(t, recA, "POST", cpath(trashed, "/to-pool"), map[string]any{}), 400, "RECRUIT_IN_TRASH")
	wantErr(t, env.Do(t, recA, "POST", cpath(999999, "/to-pool"), map[string]any{}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

func TestRecruitRecommend(t *testing.T) {
	env := testutil.New(t)
	teamA, teamB := env.ProjectTeam(t, "TeamA"), env.ProjectTeam(t, "TeamB")
	jobA, jobB := env.Job(t, "Alpha", teamA), env.Job(t, "Beta", teamB)
	id := newCandidate(t, env, recA, "Re", "13800000014", map[string]any{"job_id": jobA})
	rec := func(job int, note string) *testutil.Resp {
		return env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job, "note": note})
	}

	// only rejected or pooled candidates can be recommended
	wantErr(t, rec(jobB, ""), 400, "RECRUIT_RECOMMEND_NOT_ALLOWED")
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "面试未通过", "note": "n"}), 200)
	wantErr(t, rec(jobA, ""), 400, "RECRUIT_SAME_JOB")
	wantErr(t, rec(999999, ""), 404, "RECRUIT_TARGET_JOB_NOT_FOUND")
	wantErr(t, rec(0, ""), 400, "RECRUIT_FIELD_INVALID")
	wantErr(t, rec(jobB, strings.Repeat("n", 2001)), 400, "RECRUIT_FIELD_TOO_LONG")
	if cstr(t, env, id, "job_id") != itoa(jobA) || cstr(t, env, id, "current_status") != "淘汰" {
		t.Fatal("a refused recommendation changed the candidate")
	}

	r := rec(jobB, "更适合")
	want(t, r, 200)
	d := r.Map(t)
	if d["job_id"].(float64) != float64(jobB) || d["current_status"] != "待审" || d["rejection_reason"] != nil || d["candidate_scope"] != "pipeline" {
		t.Fatalf("recommended: %v", d)
	}
	for _, col := range []string{"rejection_reason", "rejection_note", "rejected_at", "rejected_by_user_id"} {
		if cstr(t, env, id, col) != "" {
			t.Errorf("%s was not cleared by the restart at 待审", col)
		}
	}
	evs := events(t, env, id)
	tail := evs[len(evs)-2:]
	if tail[0] != [5]string{"重新推荐到其他岗位", "TeamA · Alpha  →  TeamB · Beta。备注：更适合", "TeamA · Alpha", "TeamB · Beta", "t-rec-a"} {
		t.Fatalf("recommend event: %v", tail[0])
	}
	if tail[1] != [5]string{"状态变更", "", "淘汰", "待审", "t-rec-a"} {
		t.Fatalf("status event: %v", tail[1])
	}
	wantErr(t, env.Do(t, recA, "POST", cpath(999999, "/recommend"), map[string]any{"job_id": jobA}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

func TestRecruitActivateFromPool(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "TeamA")
	job := env.Job(t, "Alpha", team)
	id := newCandidate(t, env, recA, "Pooled", "13800000015", nil)
	want(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{"reason": "r", "direction": "d", "tags": []string{"x"}, "note": "n"}), 200)

	r := env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job})
	want(t, r, 200)
	d := r.Map(t)
	if d["candidate_scope"] != "pipeline" || d["job_id"].(float64) != float64(job) || d["current_status"] != "待审" ||
		d["reserve_reason"] != nil || d["reserved_at"] != nil {
		t.Fatalf("activated: %v", d)
	}
	if cstr(t, env, id, "reserve_tags") != "[]" || cstr(t, env, id, "reserved_by_user_id") != "" || cstr(t, env, id, "reserve_note") != "" {
		t.Fatal("the pool fields were not cleared")
	}
	evs := events(t, env, id)
	if last := evs[len(evs)-1]; last[0] != "从储备库激活到岗位" || last[2] != " · （未关联岗位）" || last[3] != "TeamA · Alpha" {
		t.Fatalf("activation event: %v", last)
	}
	if got := listNames(t, env, recA, ""); len(got) != 1 {
		t.Fatalf("an activated candidate is in the pipeline list: %v", got)
	}
}

// reject -> save to the talent pool -> activate on a vacancy: the pool keeps the rejection, the activation
// clears all four rejection fields (the schema ties them to the status 淘汰), sets 待审, and leaves both the
// activation event and the status-change event, the latter carrying the reason's history.
func TestRecruitRejectedPoolCandidateActivation(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "TeamA")
	job := env.Job(t, "Alpha", team)
	id := newCandidate(t, env, recA, "Rejected Then Pooled", "13800000181", nil)
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "薪资差距", "note": "要价太高"}), 200)
	want(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{"reason": "r", "direction": "d"}), 200)
	if cstr(t, env, id, "current_status") != "淘汰" || cstr(t, env, id, "rejection_reason") != "薪资差距" {
		t.Fatal("moving to the pool must keep the rejection")
	}

	want(t, env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job}), 200)
	if cstr(t, env, id, "current_status") != "待审" || cstr(t, env, id, "candidate_scope") != "pipeline" || cstr(t, env, id, "job_id") != itoa(job) {
		t.Fatal("not activated on the vacancy as 待审")
	}
	for _, col := range []string{"rejection_reason", "rejection_note", "rejected_at", "rejected_by_user_id"} {
		if v := cstr(t, env, id, col); v != "" {
			t.Errorf("%s survived the activation: %q", col, v)
		}
	}
	evs := events(t, env, id)
	tail := evs[len(evs)-2:]
	if tail[0][0] != "从储备库激活到岗位" || tail[1] != [5]string{"状态变更", "", "淘汰", "待审", "t-rec-a"} {
		t.Fatalf("events after the activation: %v", tail)
	}
	var reject [5]string
	for _, e := range evs {
		if e[0] == "状态变更" && e[3] == "淘汰" {
			reject = e
		}
	}
	if reject[1] != "淘汰原因：薪资差距；备注：要价太高" {
		t.Fatalf("the rejection reason must stay in its status-change event: %v", reject)
	}
}

// Saying 淘汰 again on a rejected candidate refreshes the reason, note, time and the person, and writes no
// second status-change event.
func TestRecruitRepeatedRejectionRefreshesWithoutEvent(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Twice", "13800000182", nil)
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "第一次", "note": "旧备注"}), 200)
	first := cstr(t, env, id, "rejected_at")
	changes := func() int {
		n := 0
		for _, e := range events(t, env, id) {
			if e[0] == "状态变更" {
				n++
			}
		}
		return n
	}
	if changes() != 1 {
		t.Fatalf("one status change after the first rejection, got %d", changes())
	}
	total := len(events(t, env, id))

	want(t, env.Do(t, full, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "第二次"}), 200)
	if cstr(t, env, id, "rejection_reason") != "第二次" || cstr(t, env, id, "rejection_note") != "" ||
		cstr(t, env, id, "rejected_by_user_id") != "t-full" || cstr(t, env, id, "current_status") != "淘汰" {
		t.Fatal("the rejection fields were not refreshed")
	}
	if cstr(t, env, id, "rejected_at") == first {
		t.Fatal("rejected_at was not refreshed")
	}
	if changes() != 1 || len(events(t, env, id)) != total {
		t.Fatalf("a repeated rejection wrote an event (%d status changes, %d events, was %d)", changes(), len(events(t, env, id)), total)
	}
}

// Rejecting a candidate by hand voids the offer they had accepted: they did not join, so an accepted offer must not
// stay accepted. Offers in any other status are left as they are.
func TestRecruitRejectVoidsAcceptedOffer(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Void", "13800000044", nil)
	oid := sentOffer(t, env, recA, id)
	want(t, env.Do(t, recA, "POST", opath(id, oid, "/accept"), nil), 200)
	if cstr(t, env, id, "current_status") != "待入职" {
		t.Fatalf("accepting did not move the candidate: %s", cstr(t, env, id, "current_status"))
	}
	// the candidate signed through the link: the signature and the decision time stay on the voided offer
	if err := execErr(env, `UPDATE offers SET signature_data = 'data:image/png;base64,AAAA', candidate_decided_at = now() WHERE id = $1`, oid); err != nil {
		t.Fatalf("sign the offer: %v", err)
	}

	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "其他", "note": "没来报到"}), 200)
	if got := offerStr(t, env, oid, "status"); got != "已作废" {
		t.Fatalf("offer after rejection: %q, want 已作废", got)
	}
	if offerStr(t, env, oid, "signature_data") == "" || offerStr(t, env, oid, "candidate_decided_at") == "" {
		t.Fatal("the voiding dropped the signature or the decision time")
	}
	voided := false
	for _, e := range events(t, env, id) {
		if e[0] == "Offer已作废" {
			voided = true
		}
	}
	if !voided {
		t.Fatal("no Offer已作废 event")
	}

	// an offer that was only sent is not touched by a rejection
	id2 := newCandidate(t, env, recA, "Void2", "13800000045", nil)
	oid2 := sentOffer(t, env, recA, id2)
	want(t, env.Do(t, recA, "POST", cpath(id2, "/status"), map[string]any{"status": "淘汰", "reason": "其他"}), 200)
	if got := offerStr(t, env, oid2, "status"); got != "已发出" {
		t.Fatalf("a sent offer was voided with the rejection: %q", got)
	}
}

// 待入职 is only reached by an accepted offer: a manual move there without one is refused, so the overview never
// shows someone waiting to start with no offer.
func TestRecruitOnboardingNeedsAcceptedOffer(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "Onb", "13800000046", nil)
	st := func(body map[string]any) *testutil.Resp { return env.Do(t, recA, "POST", cpath(id, "/status"), body) }

	wantErr(t, st(map[string]any{"status": "待入职"}), 409, "RECRUIT_ONBOARD_NEEDS_OFFER")
	if got := cstr(t, env, id, "current_status"); got != "待审" {
		t.Fatalf("a refused move changed the status: %s", got)
	}

	// an offer that is only sent is not enough either
	oid := sentOffer(t, env, recA, id)
	wantErr(t, st(map[string]any{"status": "待入职"}), 409, "RECRUIT_ONBOARD_NEEDS_OFFER")

	// once it is accepted the manual move is allowed (the server would have made it already, but the drawer may ask)
	want(t, env.Do(t, recA, "POST", opath(id, oid, "/accept"), nil), 200)
	want(t, st(map[string]any{"status": "面试中"}), 200)
	want(t, st(map[string]any{"status": "待入职"}), 200)
	if got := cstr(t, env, id, "current_status"); got != "待入职" {
		t.Fatalf("status after a move with an accepted offer: %s", got)
	}
}

// 已入职 means the person started: a manual move there needs the employee record that the onboarding makes.
func TestRecruitOnboardedNeedsEmployee(t *testing.T) {
	env := testutil.New(t)
	id := hireCandidate(t, env, "OnbEmp")
	st := func(body map[string]any) *testutil.Resp { return env.Do(t, full, "POST", cpath(id, "/status"), body) }

	wantErr(t, st(map[string]any{"status": "已入职"}), 409, "RECRUIT_ONBOARDED_NEEDS_EMPLOYEE")
	if got := candStatus(t, env, id); got != "待入职" {
		t.Fatalf("a refused move changed the status: %s", got)
	}

	// the employee record makes the move possible (made without marking the candidate onboarded here)
	want(t, env.Do(t, full, "POST", empCreatePath(id), empFormBody(t, env, "OnbEmp", map[string]any{"mark_onboarded": false})), 201)
	want(t, st(map[string]any{"status": "已入职"}), 200)
	if got := candStatus(t, env, id); got != "已入职" {
		t.Fatalf("status after the move with an employee record: %s", got)
	}
}
