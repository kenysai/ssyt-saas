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
