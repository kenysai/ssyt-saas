//go:build integration

package apitest

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// kit gives one owner a small, known set of recruitment data, all of it happening now: a resume in each of four
// statuses, a resume in the talent pool, an interview held and one still to come, an offer sent (and not answered),
// an offer accepted, and one hire. The report numbers of an owner are then known by hand: they are the kit's.
func kit(t *testing.T, env *testutil.Env, by string, job int) {
	t.Helper()
	now := time.Now()
	repCand(t, env, candSpec{Name: by + "-review", Job: job, By: by, Created: now})
	talking := repCand(t, env, candSpec{Name: by + "-talking", Job: job, By: by, Status: "面试中", Created: now})
	repInterview(t, env, talking, ivSpec{At: now, Result: "通过", By: by})
	repInterview(t, env, talking, ivSpec{At: tomorrowNoon(), Result: "待面试", By: by, Created: now})
	repEvent(t, env, talking, "Offer已发出", "", "", now, by)
	repOffer(t, env, talking, offerSpec{Status: "已发出", By: by})
	hired := repCand(t, env, candSpec{Name: by + "-hired", Job: job, By: by, Status: "已入职", Created: now})
	repEvent(t, env, hired, "Offer已发出", "", "", now, by)
	repEvent(t, env, hired, "Offer已接受", "待录用", "待入职", now, by)
	repOffer(t, env, hired, offerSpec{Status: "已接受", Decided: now, By: by})
	repMoved(t, env, hired, "待入职", "已入职", now)
	repCand(t, env, candSpec{Name: by + "-rejected", Job: job, By: by, Status: "淘汰", Created: now})
	repCand(t, env, candSpec{Name: by + "-pooled", By: by, Pool: true, Created: now})
}

// probe reads some numbers of one report.
type probe struct {
	name string
	path string
	read func(t *testing.T, data map[string]any) map[string]float64
}

// tomorrowNoon is noon of tomorrow in Beijing: still to come at any hour of today and never on the day after
// tomorrow, which a fixed offset from now would be when the test runs late in the evening.
func tomorrowNoon() time.Time {
	cst := time.FixedZone("CST", 8*3600)
	n := time.Now().In(cst).Add(24 * time.Hour)
	return time.Date(n.Year(), n.Month(), n.Day(), 12, 0, 0, 0, cst)
}

func tomorrow() string {
	return time.Now().Add(24 * time.Hour).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
}

func sumField(t *testing.T, rows any, key string) float64 {
	t.Helper()
	total := 0.0
	for _, r := range rows.([]any) {
		total += r.(map[string]any)[key].(float64)
	}
	return total
}

func probes() []probe {
	pick := func(paths ...string) func(*testing.T, map[string]any) map[string]float64 {
		return func(t *testing.T, d map[string]any) map[string]float64 {
			out := map[string]float64{}
			for _, p := range paths {
				out[p] = num(t, d, p)
			}
			return out
		}
	}
	return []probe{
		{"overview", "/overview", func(t *testing.T, d map[string]any) map[string]float64 {
			out := pick("funnel.0.count", "funnel.1.count", "funnel.2.count", "funnel.3.count", "kpi.recent_resumes_30d", "kpi.pending_interview_slots",
				"kpi.interviewing_candidates", "kpi.total_onboarded", "kpi.offers_awaiting_decision")(t, d)
			for st, n := range statusCounts(t, d, "status_distribution") {
				out["status "+st] = float64(n)
			}
			out["team total"] = sumField(t, d["team_performance"], "total")
			out["team onboarded"] = sumField(t, d["team_performance"], "onboarded")
			return out
		}},
		{"daily", "/daily", pick("new_resumes", "new_pipeline", "new_pool", "passed_count", "pending_count", "interviews_held")},
		{"weekly", "/weekly", func(t *testing.T, d map[string]any) map[string]float64 {
			out := pick("total_new_resumes", "total_new_pipeline", "total_new_pool", "funnel.0.count", "funnel.1.count", "funnel.3.count", "interview_breakdown.round_1")(t, d)
			out["team total"] = sumField(t, d["team_performance"], "total")
			out["trend"] = sumField(t, d["daily_resumes_trend"], "count")
			return out
		}},
		{"monthly", "/monthly", pick("total_new_resumes", "total_new_pipeline", "total_new_pool", "total_onboarded")},
		{"funnel intake", "/funnel-candidates?stage=intake", pick("total")},
		{"funnel onboarded", "/funnel-candidates?stage=onboarded", pick("total")},
		{"funnel lost at interview", "/funnel-candidates?stage=interview&loss=true", pick("total")},
		{"time to hire", "/time-to-hire", pick("total.n")},
		{"interviews", "/interviews?date_to=" + tomorrow(), pick("totals.pass", "totals.pending")},
		{"offers", "/offers", func(t *testing.T, d map[string]any) map[string]float64 {
			return pick("totals.sent", "totals.accepted", "totals.awaiting")(t, d)
		}},
		{"sources", "/sources", func(t *testing.T, d map[string]any) map[string]float64 {
			return map[string]float64{"intake": sumField(t, d["rows"], "intake"), "onboarded": sumField(t, d["rows"], "onboarded"), "pool": d["pool_intake"].(float64)}
		}},
		{"jobs", "/jobs", func(t *testing.T, d map[string]any) map[string]float64 {
			out := map[string]float64{}
			for _, r := range d["rows"].([]any) {
				for _, sc := range r.(map[string]any)["status_counts"].([]any) {
					m := sc.(map[string]any)
					out["status "+m["status"].(string)] += m["count"].(float64)
				}
			}
			return out
		}},
	}
}

func scaled(base map[string]float64, k float64, extra map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for key, v := range base {
		out[key] = v * k
	}
	for key, v := range extra {
		out[key] += v
	}
	return out
}

func sameNumbers(a, b map[string]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func renderNumbers(m map[string]float64) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := ""
	for _, k := range keys {
		s += fmt.Sprintf("%s=%v ", k, m[k])
	}
	return s
}

// The same data, read by people of every scope: every number of every report equals the hand-counted value of what
// that person may see. Four owners each have one kit; two more candidates belong to nobody and to the mock
// administrator, and only a person who sees everything may count them.
func TestEveryReportFollowsTheRecruitScope(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	env.CreateUser(t, "t-rep-own-c", 0, "t_rep_own") // a third own-scope person, who has nothing
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	owners := []string{"t-rep-own-a", "t-rep-own-b", "t-rep-dept1", "t-rep-dept2"}
	for _, o := range owners {
		kit(t, env, o, job)
	}
	repCand(t, env, candSpec{Name: "orphan", Job: job})                   // created by nobody
	repCand(t, env, candSpec{Name: "by-admin", Job: job, By: "dev_user"}) // created by the mock administrator
	extraAll := map[string]float64{}                                      // what the two extra candidates add to the numbers of somebody who sees everything

	// one kit's numbers, by hand (the offer level has two: the hire, and the person who was sent an offer)
	oneKit := map[string]map[string]float64{
		"overview": {"funnel.0.count": 4, "funnel.1.count": 1, "funnel.2.count": 2, "funnel.3.count": 1, "kpi.recent_resumes_30d": 4, "kpi.pending_interview_slots": 1,
			"kpi.interviewing_candidates": 1, "kpi.total_onboarded": 1, "kpi.offers_awaiting_decision": 1,
			"status 待审": 1, "status 待约面": 0, "status 面试中": 1, "status 待录用": 0, "status 待入职": 0, "status 已入职": 1, "status 淘汰": 1, "team total": 4, "team onboarded": 1},
		"daily":                    {"new_resumes": 5, "new_pipeline": 4, "new_pool": 1, "passed_count": 1, "pending_count": 0, "interviews_held": 1},
		"weekly":                   {"total_new_resumes": 5, "total_new_pipeline": 4, "total_new_pool": 1, "funnel.0.count": 4, "funnel.1.count": 1, "funnel.3.count": 1, "interview_breakdown.round_1": 1, "team total": 4, "trend": 5},
		"monthly":                  {"total_new_resumes": 5, "total_new_pipeline": 4, "total_new_pool": 1, "total_onboarded": 1},
		"funnel intake":            {"total": 4},
		"funnel onboarded":         {"total": 1},
		"funnel lost at interview": {"total": 3},
		"time to hire":             {"total.n": 1},
		"interviews":               {"totals.pass": 1, "totals.pending": 1},
		"offers":                   {"totals.sent": 2, "totals.accepted": 1, "totals.awaiting": 1},
		"sources":                  {"intake": 4, "onboarded": 1, "pool": 1},
		"jobs":                     {"status 待审": 1, "status 待约面": 0, "status 面试中": 1, "status 待录用": 0, "status 待入职": 0, "status 已入职": 1, "status 淘汰": 1},
	}
	// the two extra candidates are in the pipeline, in 待审, and entered now
	extra := map[string]map[string]float64{
		"overview":                 {"funnel.0.count": 2, "kpi.recent_resumes_30d": 2, "status 待审": 2, "team total": 2},
		"daily":                    {"new_resumes": 2, "new_pipeline": 2},
		"weekly":                   {"total_new_resumes": 2, "total_new_pipeline": 2, "funnel.0.count": 2, "team total": 2, "trend": 2},
		"monthly":                  {"total_new_resumes": 2, "total_new_pipeline": 2},
		"funnel intake":            {"total": 2},
		"funnel lost at interview": {"total": 2},
		"sources":                  {"intake": 2},
		"jobs":                     {"status 待审": 2},
	}
	_ = extraAll

	people := []struct {
		name   string
		who    testutil.Identity
		kits   float64
		orphan bool // sees the candidates of nobody and of the administrator
	}{
		{"admin", testutil.Admin, 4, true},
		{"scope all", repAll, 4, true},
		{"own A", repOwnA, 1, false},
		{"own B", repOwnB, 1, false},
		{"department, first member", repDept1, 2, false}, // their own kit and the other member's
		{"department, second member", repDept2, 2, false},
		{"own scope, no data", testutil.User("t-rep-own-c"), 0, false},
	}
	for _, p := range probes() {
		for _, who := range people {
			got := probeNumbers(t, env, who.who, p)
			var ex map[string]float64
			if who.orphan {
				ex = extra[p.name]
			}
			want := scaled(oneKit[p.name], who.kits, ex)
			// a key the kit does not name is 0
			for k := range got {
				if _, ok := want[k]; !ok {
					want[k] = 0
				}
			}
			for k := range want {
				if _, ok := got[k]; !ok {
					got[k] = 0
				}
			}
			if !sameNumbers(got, want) {
				t.Errorf("%s as %s:\n got  %s\n want %s", p.name, who.name, renderNumbers(got), renderNumbers(want))
			}
		}
	}

	// Property: the people whose scopes do not overlap add up to the one who sees everything (the two candidates of
	// nobody and of the administrator are the difference, and are in nobody's own scope).
	for _, p := range probes() {
		sum := map[string]float64{}
		for _, who := range []testutil.Identity{repOwnA, repOwnB} {
			for k, v := range probeNumbers(t, env, who, p) {
				sum[k] += v
			}
		}
		dept := probeNumbers(t, env, repDept1, p) // the two department members together
		for k, v := range dept {
			sum[k] += v
		}
		all := probeNumbers(t, env, testutil.Admin, p)
		for k, v := range extra[p.name] {
			all[k] -= v
		}
		if !sameNumbers(sum, all) {
			t.Errorf("%s: own A + own B + the department differ from everything less the two candidates of nobody:\n sum %s\n all %s", p.name, renderNumbers(sum), renderNumbers(all))
		}
	}
}

func probeNumbers(t *testing.T, env *testutil.Env, who testutil.Identity, p probe) map[string]float64 {
	t.Helper()
	sep := "?"
	for _, c := range p.path {
		if c == '?' {
			sep = "&"
		}
	}
	return p.read(t, repGet(t, env, who, p.path+sep+"fresh=1"))
}

// A vacancy has no owner: the number of open vacancies is the same for everybody, and the job view lists every
// vacancy to everyone who may read reports; only the people counted on them follow the scope.
func TestOpenJobsAndJobListAreNotLimitedByTheScope(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	env.Job(t, "One", team)
	env.Job(t, "Two", team)
	for _, who := range []testutil.Identity{testutil.Admin, repAll, repOwnA, repDept1} {
		ov := repGet(t, env, who, "/overview")
		if num(t, ov, "kpi.open_jobs") != 2 {
			t.Errorf("open jobs %v", ov["kpi"])
		}
		if rows := repGet(t, env, who, "/jobs")["rows"].([]any); len(rows) != 2 {
			t.Errorf("the job view lists both vacancies: %d", len(rows))
		}
	}
}
