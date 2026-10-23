//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The reports are cached for a short time, and the cache is per scope: what the administrator has just read must
// not be what a recruiter with the own scope reads next, or the data scope would only hold until somebody else had
// asked first.
func TestCacheNeverServesOneScopesNumbersToAnother(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	for i := 0; i < 2; i++ {
		repCand(t, env, candSpec{Job: job, By: "t-rep-own-a"})
	}
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-b"})
	for i := 0; i < 4; i++ {
		repCand(t, env, candSpec{Job: job, By: "t-rep-dept1"})
	}
	repCand(t, env, candSpec{Job: job}) // nobody's: only a person who sees everything counts it

	intake := func(who testutil.Identity, path string) float64 {
		return num(t, repGet(t, env, who, path), "funnel.0.count") // no fresh: the cache is in play
	}
	// the administrator first: the entry of "all" is in the cache
	if got := intake(testutil.Admin, "/overview"); got != 8 {
		t.Fatalf("admin sees everything: %v", got)
	}
	if got := intake(repOwnA, "/overview"); got != 2 {
		t.Fatalf("own A read the administrator's cached numbers (%v), not their own (2)", got)
	}
	if got := intake(repOwnB, "/overview"); got != 1 {
		t.Fatalf("own B: %v, want 1", got)
	}
	if got := intake(repDept1, "/overview"); got != 4 {
		t.Fatalf("a department scope: %v, want 4 (their own; their colleague has none)", got)
	}
	// and the other way round: a narrow scope read first does not narrow what the wide one reads later
	env.ReportHandler.ResetRecruitCache()
	if got := intake(repOwnB, "/overview"); got != 1 {
		t.Fatalf("own B first: %v", got)
	}
	if got := intake(testutil.Admin, "/overview"); got != 8 {
		t.Fatalf("the administrator read an own-scope entry (%v), not everything (8)", got)
	}
	if got := intake(repAll, "/overview"); got != 8 {
		t.Fatalf("a scope-all role shares the administrator's entry and sees everything: %v", got)
	}
	// the same holds for the other reports (a sample: they all go through one function)
	today := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	daily := func(who testutil.Identity) float64 {
		return num(t, repGet(t, env, who, "/daily?day="+today), "new_resumes")
	}
	if a, b := daily(testutil.Admin), daily(repOwnA); a != 8 || b != 2 {
		t.Fatalf("daily: admin %v (want 8), own A %v (want 2)", a, b)
	}
	hr := func(who testutil.Identity) int { return len(repGet(t, env, who, "/hr-performance")["rows"].([]any)) }
	if a, b := hr(testutil.Admin), hr(repHROwn); a <= b || b != 1 {
		t.Fatalf("hr performance: admin %d rows, an own-scope recruiter %d (want 1)", a, b)
	}
}

// A department scope is "entered by me, or by somebody in my departments", so two people with the same departments
// (here none at all) still see different candidates: the cache must not give the second the first one's numbers.
func TestCacheOfADepartmentScopeIsPerUser(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	env.CreateUser(t, "t-rep-dept-n1", 0, "t_rep_dept")
	env.CreateUser(t, "t-rep-dept-n2", 0, "t_rep_dept")
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	for i := 0; i < 3; i++ {
		repCand(t, env, candSpec{Job: job, By: "t-rep-dept-n1"})
	}
	repCand(t, env, candSpec{Job: job, By: "t-rep-dept-n2"})

	intake := func(who testutil.Identity) float64 {
		return num(t, repGet(t, env, who, "/overview"), "funnel.0.count")
	}
	n1, n2 := testutil.User("t-rep-dept-n1"), testutil.User("t-rep-dept-n2")
	if got := intake(n1); got != 3 {
		t.Fatalf("first department user: %v, want 3", got)
	}
	if got := intake(n2); got != 1 {
		t.Fatalf("a second user with the same (empty) departments read the first one's cached numbers (%v), not their own (1)", got)
	}
}

// What is read stays for the TTL (data that changed is not seen), and "refresh" (fresh=1) recomputes and replaces
// the cached copy.
func TestCacheKeepsAnswersForAWhileAndFreshRecomputes(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a"})

	count := func(path string) float64 { return num(t, repGet(t, env, testutil.Admin, path), "funnel.0.count") }
	if got := count("/overview"); got != 1 {
		t.Fatal(got)
	}
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a"})
	if got := count("/overview"); got != 1 {
		t.Fatalf("inside the TTL the second read is the cached one: %v", got)
	}
	if got := count("/overview?fresh=1"); got != 2 {
		t.Fatalf("fresh=1 sees the new candidate: %v", got)
	}
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a"})
	if got := count("/overview"); got != 2 {
		t.Fatalf("fresh replaced the cached copy: a plain read now shows it (and not the third candidate): %v", got)
	}
	// parameters are part of the key: another range is another entry
	if got := count("/overview?date_from=2020-01-01&date_to=2020-01-02"); got != 0 {
		t.Fatalf("another range, another entry: %v", got)
	}
	// a failure is not cached and a bad request never reaches it
	wantErr(t, env.Do(t, testutil.Admin, "GET", "/api/reports/recruitment/overview?date_from=bad", nil), 400, "REPORT_RECRUIT_DATE_INVALID")
}
