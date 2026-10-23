//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The hiring cycle is counted in Beijing calendar days from entry to the LAST move to 已入职 (the time line, not
// updated_at); the month's per-vacancy figure is at least 1 day per person, the team table's is not (rims' rules,
// kept as they are), and the team figure never goes below 0.
func TestCycleDaysAndMonthlyHires(t *testing.T) {
	env := testutil.New(t)
	t1, t2, t3 := env.ProjectTeam(t, "Team One"), env.ProjectTeam(t, "Team Two"), env.ProjectTeam(t, "Team Three")
	jobA := env.Job(t, "Go Engineer", t1)
	jobB := env.Job(t, "Go Engineer", t2) // the same title in another team: not the same vacancy
	jobC := env.Job(t, "QA", t3)
	const by = "t-rep-own-a"
	hire := func(job int, created string, c2 candSpec, events ...[3]string) int {
		c2.Job, c2.By = job, by
		c2.Created = mustCST(t, created)
		if c2.Status == "" {
			c2.Status = "已入职"
		}
		id := repCand(t, env, c2)
		for _, e := range events {
			repMoved(t, env, id, e[0], e[1], mustCST(t, e[2]))
		}
		return id
	}
	// 5/26 13:54 -> 6/1 12:56: six calendar days (a timedelta would truncate it to five)
	hire(jobA, "2026-05-26 13:54", candSpec{}, [3]string{"待入职", "已入职", "2026-06-01 12:56"})
	// hired the day they entered: 0 days for the team table, 1 for the month
	hire(jobA, "2026-06-10 09:00", candSpec{}, [3]string{"待入职", "已入职", "2026-06-10 17:00"})
	// onboarded twice: the last time counts (June 20th), the person once
	hire(jobB, "2026-06-01 10:00", candSpec{},
		[3]string{"待入职", "已入职", "2026-06-03 10:00"}, [3]string{"已入职", "待入职", "2026-06-05 10:00"}, [3]string{"待入职", "已入职", "2026-06-20 10:00"})
	// onboarded in June and moved back: not hired this month (rims' definition) and not onboarded now
	hire(jobB, "2026-06-02 10:00", candSpec{Status: "待入职"}, [3]string{"待入职", "已入职", "2026-06-05 10:00"})
	// onboarded in May
	hire(jobB, "2026-05-20 10:00", candSpec{}, [3]string{"待入职", "已入职", "2026-05-28 10:00"})
	hire(jobB, "2026-06-02 08:00", candSpec{}, [3]string{"待入职", "已入职", "2026-06-02 20:00"})
	// onboarded before it entered (a glitch of the data): the team's figure is not negative
	hire(jobC, "2026-06-10 09:00", candSpec{}, [3]string{"待入职", "已入职", "2026-06-08 09:00"})
	// in the bin: in nothing
	hire(jobA, "2026-06-01 09:00", candSpec{Deleted: true}, [3]string{"待入职", "已入职", "2026-06-02 09:00"})

	m := repGet(t, env, testutil.Admin, "/monthly?month=2026-06")
	if got := num(t, m, "total_onboarded"); got != 5 {
		t.Errorf("hired in June: %v, want 5 (a reversed one, May's and the bin's are not): %s", got, jsonOf(m))
	}
	rows := m["avg_cycle_days_by_job"].([]any)
	if len(rows) != 3 {
		t.Fatalf("one row per vacancy, the same title in two teams is two rows: %s", jsonOf(rows))
	}
	check := func(i int, job int, team string, n, avg float64) {
		r := rows[i].(map[string]any)
		if r["job_id"] != float64(job) || r["project_team"] != team || r["onboarded_count"] != n || r["avg_days"] != avg || r["job_title"] == "" {
			t.Errorf("row %d: %v, want job %d %s n=%v avg=%v", i, r, job, team, n, avg)
		}
	}
	check(0, jobA, "Team One", 2, 3.5)   // (6 + max(0, 1)) / 2
	check(1, jobB, "Team Two", 2, 10.0)  // (19 + 1) / 2: June 1st to June 20th, and the same-day one counts 1
	check(2, jobC, "Team Three", 1, 1.0) // a negative difference is 1 day, the least a hire takes
	// the month's team table is of the people who entered in June
	teams := m["team_performance"].([]any)
	for _, tm := range teams {
		x := tm.(map[string]any)
		if x["project_team"] == "Team One" && (x["total"] != float64(1) || x["avg_cycle_days"] != 0.0) {
			t.Errorf("team one in June (only the same-day hire entered in June): %v", x)
		}
	}

	ov := repGet(t, env, testutil.Admin, "/overview")
	teamRow := func(name string) map[string]any {
		for _, tm := range ov["team_performance"].([]any) {
			if tm.(map[string]any)["project_team"] == name {
				return tm.(map[string]any)
			}
		}
		t.Fatalf("no team %s in %s", name, jsonOf(ov["team_performance"]))
		return nil
	}
	if r := teamRow("Team One"); r["total"] != float64(2) || r["onboarded"] != float64(2) || r["rate_pct"] != 100.0 || r["avg_cycle_days"] != 3.0 {
		t.Errorf("team one (6 and 0 days): %v", r) // no floor of 1 day in the team table
	}
	if r := teamRow("Team Two"); r["total"] != float64(4) || r["onboarded"] != float64(3) || r["rate_pct"] != 75.0 || r["avg_cycle_days"] != 9.0 {
		t.Errorf("team two ((19 + 8 + 0) / 3 days; the one moved back is not onboarded): %v", r)
	}
	if r := teamRow("Team Three"); r["onboarded"] != float64(1) || r["avg_cycle_days"] != 0.0 {
		t.Errorf("team three: a negative average is 0: %v", r)
	}
	// ordered by rate, then by people hired
	if first := dig(t, ov, "team_performance.0.project_team"); first != "Team One" {
		t.Errorf("highest rate first (ties: more hired first): %s", jsonOf(ov["team_performance"]))
	}
	for i, name := range []string{"Team One", "Team Three", "Team Two"} {
		if got := dig(t, ov, "team_performance."+itoa(i)+".project_team"); got != name {
			t.Errorf("order %d: %v, want %s", i, got, name)
		}
	}
}
