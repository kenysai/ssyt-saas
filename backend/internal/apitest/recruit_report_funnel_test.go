//go:build integration

package apitest

import (
	"fmt"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// funnelPeople are the candidates of the funnel fixture, by their role in it.
type funnelPeople struct {
	team, job                                                                       int
	review, shortlisted, interviewing, pendingOffer, acceptedThenRejected, declined int
	pendingOnboard, hired, handHired, pooled, binned, rejectedPlain                 int
}

// funnelFixture builds one project team and one vacancy and eleven candidates that walk different roads through
// the funnel (see the comments), all entered by `by`. Times are recent, so the 30-day figures see them.
//
//	id                  status   how it got there                                    reaches
//	review              待审     nothing happened                                    intake
//	shortlisted         待约面   nothing happened                                    intake
//	interviewing        面试中   an interview                                        interview
//	pendingOffer        待录用   interview, moved to 待录用                           offer
//	acceptedThenRejected 淘汰    interview, accepted an offer ("Offer已接受", no       offer (by the acceptance event)
//	                             状态变更 to 待入职), later rejected
//	declined            淘汰     interview, offer sent ("Offer已发出"), declined; never  offer (by the sent offer)
//	                             stood at 待录用
//	pendingOnboard      待入职   interview, accepted an offer                         offer
//	hired               已入职   interview, 待录用, 已入职                              onboarded
//	handHired           已入职   moved by hand: no interview, no event                offer and onboarded, no interview
//	rejectedPlain       淘汰     nothing else                                         intake
//	pooled              (pool)   interview and a hire on record                       none (not in the pipeline)
//	binned              已入职   in the recycle bin                                    none
func funnelFixture(t *testing.T, env *testutil.Env, by string) funnelPeople {
	t.Helper()
	var p funnelPeople
	p.team = env.ProjectTeam(t, "Team Alpha")
	p.job = env.Job(t, "Go Engineer", p.team)
	now := time.Now()
	ago := func(h int) time.Time { return now.Add(-time.Duration(h) * time.Hour) }
	mk := func(name, status string) int {
		return repCand(t, env, candSpec{Name: name, Job: p.job, By: by, Status: status, Created: ago(100)})
	}
	talked := func(id int) { repInterview(t, env, id, ivSpec{At: ago(90), Result: "通过"}) }

	p.review = mk("review", "待审")
	p.shortlisted = mk("shortlisted", "待约面")
	p.interviewing = mk("interviewing", "面试中")
	talked(p.interviewing)
	p.pendingOffer = mk("pendingOffer", "待录用")
	talked(p.pendingOffer)
	repMoved(t, env, p.pendingOffer, "面试中", "待录用", ago(80))
	p.acceptedThenRejected = mk("acceptedThenRejected", "淘汰")
	talked(p.acceptedThenRejected)
	repEvent(t, env, p.acceptedThenRejected, "Offer已接受", "面试中", "待入职", ago(70), by)
	repMoved(t, env, p.acceptedThenRejected, "待入职", "淘汰", ago(60))
	p.declined = mk("declined", "淘汰")
	talked(p.declined)
	repEvent(t, env, p.declined, "Offer已发出", "", "", ago(70), by)
	repEvent(t, env, p.declined, "Offer已拒绝", "", "", ago(65), by)
	repMoved(t, env, p.declined, "面试中", "淘汰", ago(65))
	p.pendingOnboard = mk("pendingOnboard", "待入职")
	talked(p.pendingOnboard)
	repEvent(t, env, p.pendingOnboard, "Offer已接受", "待录用", "待入职", ago(70), by)
	p.hired = mk("hired", "已入职")
	talked(p.hired)
	repMoved(t, env, p.hired, "面试中", "待录用", ago(80))
	repMoved(t, env, p.hired, "待录用", "已入职", ago(50))
	p.handHired = mk("handHired", "已入职")
	p.rejectedPlain = mk("rejectedPlain", "淘汰")
	p.pooled = repCand(t, env, candSpec{Name: "pooled", By: by, Pool: true, Created: ago(100)})
	talked(p.pooled)
	repMoved(t, env, p.pooled, "待录用", "已入职", ago(50))
	p.binned = repCand(t, env, candSpec{Name: "binned", Job: p.job, By: by, Status: "已入职", Created: ago(100), Deleted: true})
	talked(p.binned)
	repMoved(t, env, p.binned, "待录用", "已入职", ago(50))
	return p
}

func statusCounts(t *testing.T, v any, path string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, row := range dig(t, v, path).([]any) {
		m := row.(map[string]any)
		out[m["status"].(string)] = int(m["count"].(float64))
	}
	return out
}

// The funnel counts the people who EVER reached a level, in the pipeline and in the bin of nobody; the offer level
// also takes the people who accepted an offer (no status change is written for that) and those who were sent one
// (an offer does not need the candidate to be at 待录用).
func TestOverviewFunnelCountsEveryRoadAndNoBinOrPool(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	p := funnelFixture(t, env, "t-rep-own-a")

	ov := repGet(t, env, testutil.Admin, "/overview")
	if got := funnelCounts(t, ov, "funnel"); got != [4]int{10, 6, 6, 2} {
		t.Fatalf("funnel %v, want [10 6 6 2]: %s", got, jsonOf(ov["funnel"]))
	}
	for i, want := range []string{"intake", "interview", "offer", "onboarded"} {
		if got := dig(t, ov, fmt.Sprintf("funnel.%d.stage", i)); got != want {
			t.Errorf("level %d is %v, want %s (a stable code)", i, got, want)
		}
	}
	if num(t, ov, "funnel.0.rate_pct") != 100 || num(t, ov, "funnel.1.rate_pct") != 60 || num(t, ov, "funnel.3.rate_pct") != 20 {
		t.Errorf("rates: %s", jsonOf(ov["funnel"]))
	}
	// what each level lost: the previous level less this one, never negative
	if num(t, ov, "funnel.1.lost") != 4 || num(t, ov, "funnel.2.lost") != 0 || num(t, ov, "funnel.3.lost") != 4 || num(t, ov, "funnel.1.lost_pct") != 40 {
		t.Errorf("lost: %s", jsonOf(ov["funnel"]))
	}

	// the status distribution: all seven statuses, in the pipeline's order, bin and pool left out
	rows := dig(t, ov, "status_distribution").([]any)
	if len(rows) != 7 {
		t.Fatalf("seven statuses, got %d", len(rows))
	}
	for i, st := range []string{"待审", "待约面", "面试中", "待录用", "待入职", "已入职", "淘汰"} {
		if rows[i].(map[string]any)["status"] != st {
			t.Errorf("row %d is %v, want %s", i, rows[i], st)
		}
	}
	want := map[string]int{"待审": 1, "待约面": 1, "面试中": 1, "待录用": 1, "待入职": 1, "已入职": 2, "淘汰": 3}
	if got := statusCounts(t, ov, "status_distribution"); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("status distribution %v, want %v", got, want)
	}

	// the recycle bin and the pool are in no number; bringing the bin entry back puts it in
	env.Exec(t, `UPDATE candidates SET deleted_at = NULL WHERE id = $1`, p.binned)
	ov = repGet(t, env, testutil.Admin, "/overview?fresh=1")
	if got := funnelCounts(t, ov, "funnel"); got != [4]int{11, 7, 7, 3} {
		t.Fatalf("after restoring the bin entry: %v, want [11 7 7 3]", got)
	}
	_ = p
}

// An empty database has a funnel of zeros and seven statuses of zero: no division by zero, no null lists.
func TestOverviewOfNothing(t *testing.T) {
	env := testutil.New(t)
	ov := repGet(t, env, testutil.Admin, "/overview")
	if got := funnelCounts(t, ov, "funnel"); got != [4]int{} {
		t.Fatalf("%v", got)
	}
	for i := 0; i < 4; i++ {
		if num(t, ov, fmt.Sprintf("funnel.%d.rate_pct", i)) != 0 || num(t, ov, fmt.Sprintf("funnel.%d.lost_pct", i)) != 0 {
			t.Errorf("rates of nothing are 0: %s", jsonOf(ov["funnel"]))
		}
	}
	if len(dig(t, ov, "status_distribution").([]any)) != 7 {
		t.Error("seven statuses even when empty")
	}
	if dig(t, ov, "team_performance") == nil {
		t.Error("the team table is [], not null")
	}
}

// The date range of the overview limits the funnel and the team table (the people who entered in it), not the
// figures at the top.
func TestOverviewDateRangeLimitsTheFunnelOnly(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	old := cst(2026, 1, 10, 10, 0)
	recent := time.Now().Add(-48 * time.Hour)
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: old, Status: "已入职"})
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: old})
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: recent, Status: "面试中"})

	all := repGet(t, env, testutil.Admin, "/overview")
	if got := funnelCounts(t, all, "funnel"); got[0] != 3 {
		t.Fatalf("without dates: %v", got)
	}
	jan := repGet(t, env, testutil.Admin, "/overview?date_from=2026-01-10&date_to=2026-01-10")
	if got := funnelCounts(t, jan, "funnel"); got != [4]int{2, 0, 1, 1} {
		t.Fatalf("a range of one day (the whole day, Beijing): %v", got)
	}
	if num(t, jan, "kpi.total_onboarded") != 1 || num(t, jan, "kpi.interviewing_candidates") != 1 || num(t, jan, "kpi.recent_resumes_30d") != 1 {
		t.Errorf("the figures at the top are 'now' figures whatever the range: %s", jsonOf(jan["kpi"]))
	}
	if num(t, jan, "team_performance.0.total") != 2 {
		t.Errorf("the team table follows the range: %s", jsonOf(jan["team_performance"]))
	}
	// the range is half-open in Beijing time: the last minute of Jan 10 is in, the first of Jan 11 is not
	edge := repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: cst(2026, 1, 10, 23, 59)})
	next := repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: cst(2026, 1, 11, 0, 0)})
	jan = repGet(t, env, testutil.Admin, "/overview?date_from=2026-01-10&date_to=2026-01-10&fresh=1")
	if got := funnelCounts(t, jan, "funnel"); got[0] != 3 {
		t.Fatalf("23:59 is in and 00:00 of the next day is out (ids %d, %d): %v", edge, next, got)
	}
}
