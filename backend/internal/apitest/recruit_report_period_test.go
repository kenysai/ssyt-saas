//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/testutil"
)

// The week of 2026-06-01 (Monday) to 2026-06-07: resumes per Beijing day, the funnel and team table of the people
// who entered in it, the interviews held by round.
func TestWeeklyReport(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "Team Alpha")
	job := env.Job(t, "Go Engineer", team)
	const by = "t-rep-own-a"
	ent := func(d, h int, c candSpec) int {
		c.Job, c.By, c.Created = job, by, cst(2026, 6, d, h, 0)
		return repCand(t, env, c)
	}
	ent(1, 0, candSpec{})                                                          // Monday 00:00 Beijing = Sunday 16:00 UTC: Monday
	ent(1, 23, candSpec{Status: "面试中"})                                            // Monday 23:00
	ent(3, 10, candSpec{Status: "已入职"})                                            // Wednesday
	ent(7, 23, candSpec{})                                                         // Sunday 23:00 Beijing: still this week
	repCand(t, env, candSpec{By: by, Pool: true, Created: cst(2026, 6, 3, 9, 0)})  // the pool: an event of the week, not in the funnel
	ent(8, 0, candSpec{})                                                          // next Monday: not this week
	repCand(t, env, candSpec{Job: job, By: by, Created: cst(2026, 5, 31, 23, 59)}) // last Sunday

	sick := repCand(t, env, candSpec{Job: job, By: by, Created: cst(2026, 5, 1, 9, 0)})
	round := func(r int, result string, d, h int) {
		repInterview(t, env, sick, ivSpec{Round: r, Result: result, At: cst(2026, 6, d, h, 0)})
	}
	round(1, "通过", 2, 10)
	round(1, "待定", 2, 11)
	round(1, "待面试", 2, 12) // not held yet: not in the breakdown
	round(2, "未通过", 4, 10)
	round(3, "爽约", 5, 10)
	round(5, "通过", 5, 11) // round 4 and above together
	round(4, "通过", 6, 11)
	round(1, "通过", 8, 10) // next week

	w := repGet(t, env, testutil.Admin, "/weekly?week_start=2026-06-01")
	if w["week_start"] != "2026-06-01" || w["week_end"] != "2026-06-07" {
		t.Errorf("the week: %v .. %v", w["week_start"], w["week_end"])
	}
	for path, want := range map[string]float64{"total_new_resumes": 5, "total_new_pipeline": 4, "total_new_pool": 1,
		"interview_breakdown.round_1": 2, "interview_breakdown.round_2": 1, "interview_breakdown.round_3": 1, "interview_breakdown.round_4_plus": 2} {
		if got := num(t, w, path); got != want {
			t.Errorf("%s = %v, want %v: %s", path, got, want, jsonOf(w))
		}
	}
	// the funnel and the team table are of the people who entered in the week and are in the pipeline now
	if got := funnelCounts(t, w, "funnel"); got != [4]int{4, 0, 1, 1} {
		t.Errorf("funnel %v", got)
	}
	if num(t, w, "team_performance.0.total") != 4 || num(t, w, "team_performance.0.onboarded") != 1 {
		t.Errorf("team table: %s", jsonOf(w["team_performance"]))
	}
	// seven days, in order, by Beijing day
	trend := w["daily_resumes_trend"].([]any)
	if len(trend) != 7 {
		t.Fatalf("seven days, got %d", len(trend))
	}
	want := []struct {
		date              string
		count, pipe, pool float64
	}{{"2026-06-01", 2, 2, 0}, {"2026-06-02", 0, 0, 0}, {"2026-06-03", 2, 1, 1}, {"2026-06-04", 0, 0, 0}, {"2026-06-05", 0, 0, 0}, {"2026-06-06", 0, 0, 0}, {"2026-06-07", 1, 1, 0}}
	for i, e := range want {
		row := trend[i].(map[string]any)
		if row["date"] != e.date || row["count"] != e.count || row["pipeline"] != e.pipe || row["pool"] != e.pool {
			t.Errorf("day %d: %v, want %+v", i, row, e)
		}
	}
	if sig, ok := w["signals"].([]any); !ok || len(sig) != 0 {
		t.Errorf("with nothing to compare there is no signal, and the list is []: %v", w["signals"])
	}
}

// Any day of a week gives the Monday-to-Sunday week it is in, and the answer says which week that is: a Sunday is
// the end of its week, not the start of the next (rims took any date as the start and got a 7-day window that was
// not a week).
func TestWeeklyNormalisesToMonday(t *testing.T) {
	env := testutil.New(t)
	for _, day := range []string{"2026-05-31", "2026-05-25", "2026-05-28"} {
		w := repGet(t, env, testutil.Admin, "/weekly?week_start="+day)
		if w["week_start"] != "2026-05-25" || w["week_end"] != "2026-05-31" {
			t.Errorf("%s -> %v .. %v, want 2026-05-25 .. 2026-05-31", day, w["week_start"], w["week_end"])
		}
	}
	w := repGet(t, env, testutil.Admin, "/weekly?week_start=2026-06-01")
	if w["week_start"] != "2026-06-01" {
		t.Errorf("a Monday stays: %v", w["week_start"])
	}
	// without a day: the week of today, in Beijing
	today := bizdate.Today(time.Now())
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	if got := repGet(t, env, testutil.Admin, "/weekly")["week_start"]; got != monday.Format("2006-01-02") {
		t.Errorf("default week: %v, want %s", got, monday.Format("2006-01-02"))
	}
}

// Beijing midnight is 16:00 UTC the day before: an event at Beijing 2026-06-01 00:00 is June's, one a minute
// earlier is May's, whatever zone the server runs in.
func TestTimezoneBoundariesAreBeijing(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	const by = "t-rep-own-a"
	junFirst := repCand(t, env, candSpec{Job: job, By: by, Created: time.Date(2026, 5, 31, 16, 0, 0, 0, time.UTC)}) // Beijing 06-01 00:00
	mayLast := repCand(t, env, candSpec{Job: job, By: by, Created: time.Date(2026, 5, 31, 15, 59, 0, 0, time.UTC)}) // Beijing 05-31 23:59
	_, _ = junFirst, mayLast
	june := repGet(t, env, testutil.Admin, "/monthly?month=2026-06")
	may := repGet(t, env, testutil.Admin, "/monthly?month=2026-05")
	if num(t, june, "total_new_resumes") != 1 || num(t, may, "total_new_resumes") != 1 {
		t.Fatalf("one in each month: june %v, may %v", june["total_new_resumes"], may["total_new_resumes"])
	}
	if d := repGet(t, env, testutil.Admin, "/daily?day=2026-06-01"); num(t, d, "new_resumes") != 1 || dig(t, d, "new_resume_candidates.0.candidate_id") != float64(junFirst) {
		t.Errorf("the first minute of June 1st is June 1st's: %s", jsonOf(d))
	}
	if d := repGet(t, env, testutil.Admin, "/daily?day=2026-05-31"); num(t, d, "new_resumes") != 1 {
		t.Errorf("the last minute of May 31st is May 31st's: %s", jsonOf(d))
	}
	w := repGet(t, env, testutil.Admin, "/weekly?week_start=2026-06-01")
	if dig(t, w, "daily_resumes_trend.0.count") != float64(1) {
		t.Errorf("the trend groups by Beijing day: %s", jsonOf(w["daily_resumes_trend"]))
	}
	// the default day is today in Beijing, which differs from the server's UTC day for 8 hours a day
	if d := repGet(t, env, testutil.Admin, "/daily"); d["date"] != bizdate.Today(time.Now()).Format("2006-01-02") {
		t.Errorf("default day %v, want %s", d["date"], bizdate.Today(time.Now()).Format("2006-01-02"))
	}
	if m := repGet(t, env, testutil.Admin, "/monthly"); m["month"] != bizdate.Today(time.Now()).Format("2006-01") {
		t.Errorf("default month %v", m["month"])
	}
}

// The month: resumes entered, people hired in it (the last move to 已入职 falls in it and they are onboarded now),
// and the profile of the pipeline's resumes (salary and years in stable buckets).
func TestMonthlyReport(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "Team Alpha")
	job := env.Job(t, "Go Engineer", team)
	const by = "t-rep-own-a"
	years := func(n int) *int { return &n }
	mk := func(c candSpec) int {
		c.Job, c.By = job, by
		if c.Created.IsZero() {
			c.Created = cst(2026, 6, 2, 10, 0)
		}
		return repCand(t, env, c)
	}
	mk(candSpec{Salary: "10K", Years: years(0)})
	mk(candSpec{Salary: "20-25K", Years: years(2)})
	mk(candSpec{Salary: "20000-25000", Years: years(4)}) // yuan: the 15-25K bucket, not 35K+
	mk(candSpec{Salary: "50K", Years: years(6)})
	mk(candSpec{Salary: "", Years: years(10)})
	mk(candSpec{Salary: "面议"})
	mk(candSpec{Salary: "30K", Years: years(1), Created: cst(2026, 5, 20, 10, 0)})                                  // May: not in June's profile
	repCand(t, env, candSpec{By: by, Pool: true, Salary: "99K", Years: years(20), Created: cst(2026, 6, 2, 10, 0)}) // the pool is not profiled

	m := repGet(t, env, testutil.Admin, "/monthly?month=2026-06")
	if m["month"] != "2026-06" || num(t, m, "total_new_resumes") != 7 || num(t, m, "total_new_pipeline") != 6 || num(t, m, "total_new_pool") != 1 {
		t.Errorf("month totals: %s", jsonOf(m))
	}
	salary := map[string]float64{}
	for _, b := range m["salary_distribution"].([]any) {
		salary[b.(map[string]any)["bucket"].(string)] = b.(map[string]any)["count"].(float64)
	}
	if salary["lt15"] != 1 || salary["15_25"] != 2 || salary["25_35"] != 0 || salary["gte35"] != 1 || salary["unfilled"] != 2 {
		t.Errorf("salary buckets: %v", salary)
	}
	exp := map[string]float64{}
	for _, b := range m["experience_distribution"].([]any) {
		exp[b.(map[string]any)["bucket"].(string)] = b.(map[string]any)["count"].(float64)
	}
	if exp["fresh"] != 2 || exp["1_2"] != 1 || exp["3_4"] != 1 || exp["5_7"] != 1 || exp["8_plus"] != 1 {
		t.Errorf("experience buckets: %v", exp)
	}
	var order []string
	for _, b := range m["salary_distribution"].([]any) {
		order = append(order, b.(map[string]any)["bucket"].(string))
	}
	if strings.Join(order, ",") != "lt15,15_25,25_35,gte35,unfilled" {
		t.Errorf("buckets keep their order: %v", order)
	}
}
