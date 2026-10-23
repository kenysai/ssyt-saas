//go:build integration

package apitest

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Moving a person to the talent pool changes the figures that say where people stand now (the funnel, the status
// distribution, the load of a recruiter) and none of the figures that say what happened (resumes entered, interviews
// held, offers sent, people hired): last month's report must read the same today as yesterday. A port of rims'
// test_scope_regression.
func TestPoolMoveChangesStockFiguresAndNoEventFigure(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	const by = "t-rep-own-a"

	// X entered on 06-02, was interviewed on 06-03, was sent an offer on 06-10, accepted on 06-12 and started on 06-20
	x := repCand(t, env, candSpec{Name: "X", Job: job, By: by, Status: "已入职", Created: mustCST(t, "2026-06-02 10:00")})
	repInterview(t, env, x, ivSpec{At: mustCST(t, "2026-06-03 10:00"), Result: "通过", By: "t-rep-hr"})
	repEvent(t, env, x, "Offer已发出", "", "", mustCST(t, "2026-06-10 10:00"), "t-rep-hr")
	repEvent(t, env, x, "Offer已接受", "待录用", "待入职", mustCST(t, "2026-06-12 10:00"), "t-rep-hr")
	repOffer(t, env, x, offerSpec{Status: "已接受", Decided: mustCST(t, "2026-06-12 10:00")})
	repMoved(t, env, x, "待入职", "已入职", mustCST(t, "2026-06-20 10:00"))
	// Y is in hand and waiting for a first look
	y := repCand(t, env, candSpec{Name: "Y", Job: job, By: by, Status: "待审", Created: mustCST(t, "2026-06-04 10:00")})

	type snapshot map[string]string
	read := func() snapshot {
		s := snapshot{}
		add := func(name string, v any) { b, _ := json.Marshal(v); s[name] = string(b) }
		pick := func(path string, keys ...string) any {
			m := repGet(t, env, testutil.Admin, path+"&fresh=1")
			out := map[string]any{}
			for _, k := range keys {
				out[k] = dig(t, m, k)
			}
			return out
		}
		// event figures
		add("daily 06-02 total", pick("/daily?day=2026-06-02", "new_resumes"))
		add("daily 06-03 interviews", pick("/daily?day=2026-06-03", "interviews_held", "passed_count"))
		add("weekly interviews", pick("/weekly?week_start=2026-06-01", "total_new_resumes", "interview_breakdown.round_1"))
		add("monthly", pick("/monthly?month=2026-06", "total_new_resumes", "total_onboarded"))
		add("hr events", pick("/hr-performance?days=3650", "rows.0.new_resumes", "rows.0.interviews_scheduled", "rows.0.interviews_passed", "rows.0.offers_sent", "rows.0.onboarded", "team_onboarded"))
		add("analysis interviews", pick("/interviews?date_from=2026-06-01&date_to=2026-06-30", "totals.pass"))
		add("analysis offers", pick("/offers?date_from=2026-06-01&date_to=2026-06-30", "totals.sent", "totals.accepted"))
		add("analysis time to hire", pick("/time-to-hire?date_from=2026-06-01&date_to=2026-06-30", "total.n"))
		// stock figures
		add("funnel", pick("/overview?x=1", "funnel.0.count", "funnel.1.count", "funnel.2.count", "funnel.3.count", "kpi.total_onboarded"))
		add("status distribution", repGet(t, env, testutil.Admin, "/overview?fresh=1")["status_distribution"])
		add("hr stock", pick("/hr-performance?days=3650", "rows.0.active_candidates", "rows.0.pending_review"))
		add("sources", pick("/sources?date_from=2026-06-01&date_to=2026-06-30", "rows"))
		return s
	}
	before := read()
	if before["funnel"] != `{"funnel.0.count":2,"funnel.1.count":1,"funnel.2.count":1,"funnel.3.count":1,"kpi.total_onboarded":1}` {
		t.Fatalf("the fixture: %s", before["funnel"])
	}

	// X has started, which the API no longer lets into the pool (RECRUIT_POOL_STATUS_BLOCKED); the figures must still
	// read right for a hired person who is in the pool all the same, as the rows migrated from before the rule are
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', job_id = NULL, reserved_at = NOW() WHERE id = $1`, x)
	want(t, env.Do(t, testutil.Admin, "POST", cpath(y, "/to-pool"), map[string]any{}), 200)
	after := read()

	for _, name := range []string{"daily 06-02 total", "daily 06-03 interviews", "weekly interviews", "monthly", "hr events", "analysis interviews", "analysis offers", "analysis time to hire"} {
		if before[name] != after[name] {
			t.Errorf("an event figure changed when two people went to the pool: %s\n before %s\n after  %s", name, before[name], after[name])
		}
	}
	for _, name := range []string{"funnel", "status distribution", "hr stock", "sources"} {
		if before[name] == after[name] {
			t.Errorf("a stock figure did not follow the people into the pool: %s = %s", name, after[name])
		}
	}
	if after["funnel"] != `{"funnel.0.count":0,"funnel.1.count":0,"funnel.2.count":0,"funnel.3.count":0,"kpi.total_onboarded":0}` {
		t.Errorf("the funnel after: %s", after["funnel"])
	}
	if got := statusCounts(t, map[string]any{"s": jsonDecode(t, after["status distribution"])}, "s"); fmt.Sprint(got) != fmt.Sprint(map[string]int{"待审": 0, "待约面": 0, "面试中": 0, "待录用": 0, "待入职": 0, "已入职": 0, "淘汰": 0}) {
		t.Errorf("status distribution after: %v", got)
	}
	if after["hr stock"] != `{"rows.0.active_candidates":0,"rows.0.pending_review":0}` {
		t.Errorf("the recruiter's load: %s", after["hr stock"])
	}
	// what stays is the entry split by where the person is now: the total is the same, the pipeline part moved
	m := repGet(t, env, testutil.Admin, "/monthly?month=2026-06&fresh=1")
	if num(t, m, "total_new_pipeline") != 0 || num(t, m, "total_new_pool") != 2 {
		t.Errorf("the entry of June is the same two resumes, now both in the pool: %s", jsonOf(m))
	}
}

func jsonDecode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
