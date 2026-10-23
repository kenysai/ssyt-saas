//go:build integration

package apitest

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func hrRows(t *testing.T, v any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, r := range dig(t, v, "rows").([]any) {
		m := r.(map[string]any)
		out[m["user_id"].(string)] = m
	}
	return out
}

func hrIDs(rows map[string]map[string]any) string {
	var ids []string
	for id := range rows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// The recruiters' efficiency table: output of the window (events) next to the load as of now (stock), per person.
func TestHRPerformanceNumbers(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	now := time.Now()
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	const a = "t-rec-a"

	a1 := repCand(t, env, candSpec{Name: "a1", Job: job, By: a, Status: "已入职", Created: ago(5)})
	repMoved(t, env, a1, "待入职", "已入职", ago(3))
	a2 := repCand(t, env, candSpec{Name: "a2", Job: job, By: a, Status: "待审", Created: ago(10)})
	a3 := repCand(t, env, candSpec{Name: "a3", Job: job, By: a, Status: "面试中", Created: ago(40)})
	repCand(t, env, candSpec{Name: "a4", By: a, Pool: true, Created: ago(2)})
	a5 := repCand(t, env, candSpec{Name: "a5", Job: job, By: a, Created: ago(2), Deleted: true})

	// interviews recorded by a: six in the window (two of them held and passed, one failed), one before it, one of the bin
	for _, r := range []string{"通过", "通过", "未通过", "爽约", "待面试", "待定"} {
		repInterview(t, env, a1, ivSpec{At: ago(4), Created: ago(5), Result: r, By: a})
	}
	repInterview(t, env, a1, ivSpec{At: ago(40), Created: ago(40), Result: "通过", By: a})
	repInterview(t, env, a5, ivSpec{At: ago(4), Created: ago(5), Result: "通过", By: a})
	// offers sent by a: two events in the window (one on the person who entered 40 days ago), one before it, one on the bin
	repEvent(t, env, a1, "Offer已发出", "", "", ago(4), a)
	repEvent(t, env, a3, "Offer已发出", "", "", ago(20), a)
	repEvent(t, env, a3, "Offer已发出", "", "", ago(45), a)
	repEvent(t, env, a5, "Offer已发出", "", "", ago(4), a)
	repOffer(t, env, a2, offerSpec{Status: "已撤回", By: a}) // drafted and withdrawn, never sent: rims counted it
	// an administrator's own entry shows; one with nothing does not
	env.CreateUser(t, "t-adm-busy", 0, "admin")
	env.CreateUser(t, "t-adm-idle", 0, "admin")
	repCand(t, env, candSpec{Name: "adm1", Job: job, By: "t-adm-busy", Created: ago(1)})

	res := repGet(t, env, testutil.Admin, "/hr-performance?days=30&stale_days=14")
	rows := hrRows(t, res)
	if _, ok := rows["t-adm-idle"]; ok {
		t.Error("an administrator without output is not a recruiter of the table")
	}
	if _, ok := rows["t-adm-busy"]; !ok {
		t.Error("an administrator with output is in it")
	}
	if _, ok := rows["t-none"]; ok {
		t.Error("somebody who cannot edit recruitment data is not in it")
	}
	ra := rows[a]
	num := func(m map[string]any, k string) float64 { return m[k].(float64) }
	for k, want := range map[string]float64{
		"new_resumes": 3, "new_resumes_pipeline": 2, "new_resumes_pool": 1, // a1, a2 and the pool person; a3 is 40 days old, a5 is in the bin
		"interviews_scheduled": 6, "interviews_passed": 2, "interviews_failed": 1,
		"offers_sent": 2, "onboarded": 1,
		"active_candidates": 2, "pending_review": 1, "stale_candidates": 1, // a2 and a3 are in hand; a3 has not moved for 40 days; the pool is not load
	} {
		if num(ra, k) != want {
			t.Errorf("%s = %v, want %v: %v", k, ra[k], want, ra)
		}
	}
	if ra["interview_pass_rate_pct"] != 66.7 { // 2 / (2 + 1): the no-show, the undecided and the pending ones are not in it
		t.Errorf("pass rate %v", ra["interview_pass_rate_pct"])
	}
	if ra["resume_to_onboard_rate_pct"] != 33.3 { // of the three who entered in the window, one is onboarded now
		t.Errorf("resume to onboard %v", ra["resume_to_onboard_rate_pct"])
	}
	// somebody who may edit and did nothing is in the table with nothing, and a rate with nobody to divide is null
	rb := rows["t-rec-b"]
	if rb == nil || num(rb, "new_resumes") != 0 || rb["interview_pass_rate_pct"] != nil || rb["resume_to_onboard_rate_pct"] != nil {
		t.Errorf("t-rec-b: %v", rb)
	}
	// the team
	if num(res, "team_new_resumes") != 4 || num(res, "team_onboarded") != 1 || num(res, "team_stale_candidates") != 1 || num(res, "active_user_count") != 2 {
		t.Errorf("team: %s", jsonOf(res))
	}
	if res["team_resume_to_onboard_rate_pct"] != 25.0 { // 1 of the 4 who entered
		t.Errorf("team rate %v", res["team_resume_to_onboard_rate_pct"])
	}
	if num(res, "days") != 30 || num(res, "stale_days") != 14 {
		t.Errorf("echo: %v %v", res["days"], res["stale_days"])
	}
	if ids := dig(t, res, "rows.0.user_id"); ids != a {
		t.Errorf("the most resumes first: %v", ids)
	}

	// the window is days: a1 (5 days old) and the pool person are in 7 days, a2 (10) is not; a shorter stale limit
	// catches a2
	seven := hrRows(t, repGet(t, env, testutil.Admin, "/hr-performance?days=7&stale_days=7"))[a]
	if num(seven, "new_resumes") != 2 || num(seven, "interviews_scheduled") != 6 || num(seven, "offers_sent") != 1 || num(seven, "stale_candidates") != 2 {
		t.Errorf("7 days: %v", seven)
	}
	_ = a2
}

// Recruiters see the efficiency of their own scope only: a department manager the department's people and the
// candidates they may see, a recruiter with the own scope only themselves.
func TestHRPerformanceFollowsTheScope(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	mk := func(by string, n int) {
		for i := 0; i < n; i++ {
			repCand(t, env, candSpec{Job: job, By: by})
		}
	}
	mk("t-rep-hrdept", 2)
	mk("t-rep-hrmate", 1)
	mk("t-rep-hrown", 4)
	mk("t-rec-a", 3)

	all := hrRows(t, repGet(t, env, testutil.Admin, "/hr-performance"))
	for _, id := range []string{"t-rep-hrdept", "t-rep-hrmate", "t-rep-hrown", "t-rec-a"} {
		if all[id] == nil {
			t.Fatalf("admin sees %s: %s", id, hrIDs(all))
		}
	}
	dept := hrRows(t, repGet(t, env, repHRDept, "/hr-performance"))
	if hrIDs(dept) != "t-rep-hrdept,t-rep-hrmate" || dept["t-rep-hrdept"]["new_resumes"] != 2.0 || dept["t-rep-hrmate"]["new_resumes"] != 1.0 {
		t.Errorf("a department manager sees the department's people and counts: %s %v", hrIDs(dept), dept)
	}
	own := hrRows(t, repGet(t, env, repHROwn, "/hr-performance"))
	if hrIDs(own) != "t-rep-hrown" || own["t-rep-hrown"]["new_resumes"] != 4.0 {
		t.Errorf("an own-scope recruiter sees only themselves: %s %v", hrIDs(own), own)
	}
	mate := hrRows(t, repGet(t, env, repHRMate, "/hr-performance"))
	if hrIDs(mate) != "t-rep-hrmate" || mate["t-rep-hrmate"]["new_resumes"] != 1.0 {
		t.Errorf("own scope, though in a department: %s", hrIDs(mate))
	}
	res := repGet(t, env, repHROwn, "/hr-performance")
	if num(t, res, "team_new_resumes") != 4 {
		t.Errorf("the team line is the visible people's: %s", jsonOf(res))
	}
}

// Somebody else's interview or offer on a candidate the user may see does not put that person in the table of an
// own or department scope, nor add to their counts: only the people of the scope are in it.
func TestHRPerformanceShowsNoOneOutsideTheScope(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	c := repCand(t, env, candSpec{Job: job, By: "t-rep-hrown"})
	repInterview(t, env, c, ivSpec{At: time.Now(), Created: time.Now(), Result: "通过", By: "t-rec-a"})
	repInterview(t, env, c, ivSpec{At: time.Now(), Created: time.Now(), Result: "通过", By: "t-rep-hrown"})
	repEvent(t, env, c, "Offer已发出", "", "", time.Now(), "t-rec-a")
	repEvent(t, env, c, "Offer已发出", "", "", time.Now(), "t-rep-hrown")

	own := hrRows(t, repGet(t, env, repHROwn, "/hr-performance"))
	if hrIDs(own) != "t-rep-hrown" || own["t-rep-hrown"]["interviews_scheduled"] != 1.0 || own["t-rep-hrown"]["offers_sent"] != 1.0 {
		t.Errorf("an own-scope recruiter sees only their own interviews and offers: %s %v", hrIDs(own), own)
	}
	all := hrRows(t, repGet(t, env, testutil.Admin, "/hr-performance"))
	if all["t-rec-a"]["interviews_scheduled"] != 1.0 || all["t-rec-a"]["offers_sent"] != 1.0 {
		t.Errorf("the whole company sees both: %v", all["t-rec-a"])
	}
}

// Somebody who was moved to 已入职 and back is not onboarded: the same rule as the monthly report's (the last move,
// and onboarded now).
func TestHRPerformanceDoesNotCountAReversedHire(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	now := time.Now()
	c := repCand(t, env, candSpec{Job: job, By: "t-rec-a", Status: "待入职", Created: now.AddDate(0, 0, -5)})
	repMoved(t, env, c, "待入职", "已入职", now.AddDate(0, 0, -3))
	repMoved(t, env, c, "已入职", "待入职", now.AddDate(0, 0, -2))
	if got := hrRows(t, repGet(t, env, testutil.Admin, "/hr-performance"))["t-rec-a"]["onboarded"]; got != 0.0 {
		t.Errorf("a reversed hire counted: %v", got)
	}
}
