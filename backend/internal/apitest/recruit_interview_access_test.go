//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type interviewRoute struct {
	name, method, path string
	body               any
	write              bool
}

// interviewRoutes are the five routes that take a candidate and (but the first two) an interview of it.
func interviewRoutes(cid, iid int) []interviewRoute {
	return []interviewRoute{
		{"list", "GET", ipath(cid, ""), nil, false},
		{"create", "POST", ipath(cid, ""), interviewBody(nil), true},
		{"update", "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"technical_feedback": "changed"}, true},
		{"delete", "DELETE", ipath(cid, "/"+itoa(iid)), nil, true},
		{"feedback token", "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), map[string]any{}, true},
	}
}

// untouched checks that nothing about the candidate's interviews changed.
func untouched(t *testing.T, env *testutil.Env, what string, cid, iid, wantCount int, wantStatus string) {
	t.Helper()
	if n := interviewCount(t, env, cid); n != wantCount {
		t.Errorf("%s: %d interviews, want %d", what, n, wantCount)
	}
	if istr(t, env, iid, "technical_feedback") != "" || istr(t, env, iid, "feedback_token") != "" {
		t.Errorf("%s: the interview was changed", what)
	}
	if statusOf(t, env, cid) != wantStatus {
		t.Errorf("%s: the candidate moved to %s", what, statusOf(t, env, cid))
	}
}

func TestInterviewRoutesNeedLogin(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Anon", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	all := append(interviewRoutes(cid, iid),
		interviewRoute{"range", "GET", "/api/interviews/range?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil, false},
		interviewRoute{"parse-link", "POST", "/api/interviews/parse-link", map[string]any{"text": "x"}, true},
		interviewRoute{"interviewer options", "GET", "/api/interviews/interviewer-options", nil, false})
	for _, r := range all {
		wantErr(t, env.Do(t, testutil.Anonymous, r.method, r.path, r.body), 401, "UNAUTHORIZED")
		wantErr(t, env.Do(t, noPerm, r.method, r.path, r.body), 403, "FORBIDDEN")
	}
	untouched(t, env, "anonymous and unprivileged requests", cid, iid, 1, "面试中")
}

// recruit:view reads the interviews and the calendar; every write needs recruit:edit.
func TestInterviewPermissions(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Perm", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	for _, r := range interviewRoutes(cid, iid) {
		got := env.Do(t, recView, r.method, r.path, r.body)
		if r.write {
			wantErr(t, got, 403, "FORBIDDEN")
		} else {
			want(t, got, 200)
		}
	}
	untouched(t, env, "a view-only user", cid, iid, 1, "面试中")
	want(t, env.Do(t, recView, "GET", "/api/interviews/range?start=2026-05-25T00:00:00Z&end=2026-06-10T00:00:00Z", nil), 200)
	// the invitation parser and the interviewer options are for people who schedule
	wantErr(t, env.Do(t, recView, "POST", "/api/interviews/parse-link", map[string]any{"text": "x"}), 403, "FORBIDDEN")
	wantErr(t, env.Do(t, recView, "GET", "/api/interviews/interviewer-options", nil), 403, "FORBIDDEN")
	for _, who := range []testutil.Identity{testutil.Admin, full} {
		want(t, env.Do(t, who, "GET", ipath(cid, ""), nil), 200)
	}
}

// Whose candidate it is decides who sees its interviews: out of scope, in the recycle bin and nonexistent are the
// same 404 on every route (never a 403 that confirms the candidate exists).
func TestInterviewVisibilityFollowsTheCandidate(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Mine", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	untouchedNow := func(what string) { untouched(t, env, what, cid, iid, 1, "面试中") }

	for _, who := range []struct {
		name string
		id   testutil.Identity
	}{{"another recruiter with own scope", recB}, {"a department-scope user with no department", recDept}} {
		for _, r := range interviewRoutes(cid, iid) {
			wantErr(t, env.Do(t, who.id, r.method, r.path, r.body), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
		}
		untouchedNow(who.name)
	}

	// nonexistent
	for _, r := range interviewRoutes(999999, iid) {
		wantErr(t, env.Do(t, recA, r.method, r.path, r.body), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	}

	// in the recycle bin: the owner gets the same 404 until it is restored
	want(t, env.Do(t, recA, "DELETE", cpath(cid, ""), nil), 204)
	for _, who := range []testutil.Identity{recA, testutil.Admin} {
		for _, r := range interviewRoutes(cid, iid) {
			wantErr(t, env.Do(t, who, r.method, r.path, r.body), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
		}
	}
	untouchedNow("a trashed candidate")
	want(t, env.Do(t, recA, "POST", cpath(cid, "/restore"), nil), 200)
	want(t, env.Do(t, recA, "GET", ipath(cid, ""), nil), 200)
}

// An interview is reached through its own candidate only.
func TestInterviewOfAnotherCandidateIsNotFound(t *testing.T) {
	env := testutil.New(t)
	one := candidateIn(t, env, "One", "面试中", 0)
	two := candidateIn(t, env, "Two", "面试中", 0)
	iidTwo := idOf(addInterview(t, env, recA, two, nil))
	for _, r := range interviewRoutes(one, iidTwo)[2:] { // update, delete, feedback token
		wantErr(t, env.Do(t, recA, r.method, r.path, r.body), 404, "RECRUIT_INTERVIEW_NOT_FOUND")
	}
	wantErr(t, env.Do(t, recA, "PUT", ipath(one, "/999999"), map[string]any{}), 404, "RECRUIT_INTERVIEW_NOT_FOUND")
	untouched(t, env, "an interview reached through the wrong candidate", two, iidTwo, 1, "面试中")
	if interviewCount(t, env, one) != 0 {
		t.Error("nothing is created on the other candidate")
	}
}

// pinned: parity with manual status change; revisit with the pool rules. Creating an interview for a talent-pool
// candidate is refused, but editing one that already exists (booked before the candidate went to the pool) is
// not: a result of 未通过 still rejects the candidate, exactly as a manual status change of a pool candidate would.
func TestInterviewUpdateOfPoolCandidateIsAllowed(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Pooled edit", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	want(t, env.Do(t, recA, "POST", cpath(cid, "/to-pool"), map[string]any{}), 200)
	want(t, env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"result": "未通过"}), 200)
	if got := statusOf(t, env, cid); got != "淘汰" {
		t.Errorf("pinned: the update moved the pool candidate to 淘汰, now %s", got)
	}
	if got := cstr(t, env, cid, "candidate_scope"); got != "pool" {
		t.Errorf("the candidate stays in the pool, scope %s", got)
	}
}

// A department-scope user sees and changes the interviews of the candidates of their department (own entries and
// those of colleagues, sub-departments included) and gets the same 404 for everybody else's.
func TestInterviewDepartmentScope(t *testing.T) {
	env := testutil.New(t)
	_, child, grand := env.DeptTree(t)
	other := env.Department(t, "Elsewhere", 0)
	me := env.CreateUser(t, "u-dept-boss", env.Employee(t, "Boss", child), "t_rec_dept")
	env.CreateUser(t, "u-dept-peer", env.Employee(t, "Peer", grand), "t_rec_own")
	env.CreateUser(t, "u-dept-stranger", env.Employee(t, "Stranger", other), "t_rec_own")

	mine := env.Candidate(t, "Mine", 0, "u-dept-boss")
	peers := env.Candidate(t, "Peers", 0, "u-dept-peer")
	theirs := env.Candidate(t, "Theirs", 0, "u-dept-stranger")
	iMine := putInterview(t, env, mine, "2026-06-01T01:00:00Z", "待面试", nil)
	iPeer := putInterview(t, env, peers, "2026-06-01T02:00:00Z", "待面试", nil)
	iTheirs := putInterview(t, env, theirs, "2026-06-01T03:00:00Z", "待面试", nil)

	// the calendar
	if got := calendarIDs(t, env, me, rangePath("2026-06-01T00:00:00Z", "2026-06-02T00:00:00Z", "")); !sameInts(got, []int{iMine, iPeer}) {
		t.Errorf("the department's calendar: %v, want [%d %d] (not %d)", got, iMine, iPeer, iTheirs)
	}

	// list
	want(t, env.Do(t, me, "GET", ipath(mine, ""), nil), 200)
	if l := decodeList(t, env.Do(t, me, "GET", ipath(peers, ""), nil)); len(l) != 1 {
		t.Errorf("a colleague's interviews: %v", l)
	}
	wantErr(t, env.Do(t, me, "GET", ipath(theirs, ""), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")

	// create
	want(t, env.Do(t, me, "POST", ipath(peers, ""), interviewBody(nil)), 201)
	want(t, env.Do(t, me, "POST", ipath(mine, ""), interviewBody(nil)), 201)
	wantErr(t, env.Do(t, me, "POST", ipath(theirs, ""), interviewBody(nil)), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if interviewCount(t, env, theirs) != 1 || interviewCount(t, env, peers) != 2 {
		t.Error("an interview was created for the wrong candidate")
	}

	// update
	want(t, env.Do(t, me, "PUT", ipath(peers, "/"+itoa(iPeer)), map[string]any{"technical_feedback": "ok"}), 200)
	wantErr(t, env.Do(t, me, "PUT", ipath(theirs, "/"+itoa(iTheirs)), map[string]any{"technical_feedback": "no"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if istr(t, env, iPeer, "technical_feedback") != "ok" || istr(t, env, iTheirs, "technical_feedback") != "" {
		t.Error("the update reached the wrong interview")
	}

	// feedback token
	want(t, env.Do(t, me, "POST", ipath(peers, "/"+itoa(iPeer)+"/feedback-token"), nil), 200)
	wantErr(t, env.Do(t, me, "POST", ipath(theirs, "/"+itoa(iTheirs)+"/feedback-token"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if istr(t, env, iPeer, "feedback_token") == "" || istr(t, env, iTheirs, "feedback_token") != "" {
		t.Error("the feedback link was made for the wrong interview")
	}

	// delete
	want(t, env.Do(t, me, "DELETE", ipath(peers, "/"+itoa(iPeer)), nil), 204)
	wantErr(t, env.Do(t, me, "DELETE", ipath(theirs, "/"+itoa(iTheirs)), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if env.QueryInt(t, `SELECT count(*) FROM interviews WHERE id = $1`, iTheirs) != 1 || env.QueryInt(t, `SELECT count(*) FROM interviews WHERE id = $1`, iPeer) != 0 {
		t.Error("the delete reached the wrong interview")
	}
}
