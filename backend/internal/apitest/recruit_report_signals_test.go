//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// bulkInterviews books n interviews of the candidate with the result, one every `every` hours from `from`.
func bulkInterviews(t *testing.T, env *testutil.Env, candID, n int, result string, from time.Time) {
	t.Helper()
	env.Exec(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, result, recorded_by_user_id)
		SELECT $1, $2::timestamptz + (g || ' hours')::interval, 'X', $3, 't-rep-hr' FROM generate_series(1, $4) g`, candID, from, result, n)
}

func signalCodes(t *testing.T, v any) string {
	t.Helper()
	var codes []string
	for _, s := range dig(t, v, "signals").([]any) {
		codes = append(codes, s.(map[string]any)["code"].(string))
	}
	return strings.Join(codes, ",")
}

// A week that is clearly worse than the eight before it gets a signal, in the numbers (the words are the screen's).
// The comparison is of event rates, so a week whose people simply have not had the time to go through the funnel is
// no alarm.
func TestWeeklySignals(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	const by = "t-rep-own-a"
	c := repCand(t, env, candSpec{Job: job, By: by, Created: mustCST(t, "2026-01-01 10:00")})
	// the eight weeks before 2026-06-01: 36 passed and 14 failed (72%), 5 no-shows, 20 offers accepted and 10 declined
	base := mustCST(t, "2026-04-10 10:00")
	bulkInterviews(t, env, c, 36, "通过", base)
	bulkInterviews(t, env, c, 14, "未通过", base)
	bulkInterviews(t, env, c, 5, "爽约", base)
	for i := 0; i < 30; i++ {
		o := repCand(t, env, candSpec{Job: job, By: by, Status: "待入职", Created: mustCST(t, "2026-01-02 10:00")})
		st := "已接受"
		if i >= 20 {
			st = "已拒绝"
		}
		repOffer(t, env, o, offerSpec{Status: st, Decided: mustCST(t, "2026-05-10 10:00")})
	}
	env.Exec(t, `INSERT INTO candidates (name, phone, job_id, created_by_user_id, resume_text, created_at, updated_at)
		SELECT 'old' || g, '135' || lpad(g::text, 8, '0'), $1, $2, 'r', $3::timestamptz + (g || ' hours')::interval, $3::timestamptz FROM generate_series(1, 80) g`,
		job, by, mustCST(t, "2026-04-12 10:00")) // 80 resumes in the eight weeks: ten a week

	// a bad week: 4 of 12 interviews passed (33%), only 2 resumes came in
	week := mustCST(t, "2026-06-02 10:00")
	bulkInterviews(t, env, c, 4, "通过", week)
	bulkInterviews(t, env, c, 8, "未通过", week)
	repCand(t, env, candSpec{Job: job, By: by, Created: mustCST(t, "2026-06-02 11:00")})
	repCand(t, env, candSpec{Job: job, By: by, Created: mustCST(t, "2026-06-03 11:00")})

	w := repGet(t, env, testutil.Admin, "/weekly?week_start=2026-06-01")
	if got := signalCodes(t, w); got != "INTAKE_DROP,INTERVIEW_PASS_LOW" {
		t.Fatalf("signals: %s (%s)", got, jsonOf(w["signals"]))
	}
	for _, s := range w["signals"].([]any) {
		m := s.(map[string]any)
		switch m["code"] {
		case "INTERVIEW_PASS_LOW":
			if m["cur"] != 33.3 || m["base"] != 72.0 || m["cur_n"] != 12.0 || m["base_n"] != 50.0 {
				t.Errorf("the pass rate signal: %v", m)
			}
		case "INTAKE_DROP":
			if m["cur"] != 2.0 || m["base"] != 10.0 {
				t.Errorf("the intake signal: %v", m)
			}
		}
	}
}

// An ordinary week gets no signal; neither does a week of people who have not been through the funnel yet.
func TestWeeklyNoFalseAlarm(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	const by = "t-rep-own-a"
	c := repCand(t, env, candSpec{Job: job, By: by, Created: mustCST(t, "2026-01-01 10:00")})
	base := mustCST(t, "2026-04-10 10:00")
	bulkInterviews(t, env, c, 36, "通过", base)
	bulkInterviews(t, env, c, 14, "未通过", base)
	env.Exec(t, `INSERT INTO candidates (name, phone, job_id, created_by_user_id, resume_text, created_at, updated_at)
		SELECT 'old' || g, '135' || lpad(g::text, 8, '0'), $1, $2, 'r', $3::timestamptz + (g || ' hours')::interval, $3::timestamptz FROM generate_series(1, 80) g`,
		job, by, mustCST(t, "2026-04-12 10:00"))
	// a week like the others: 8 of 12 passed (67%), ten resumes, none of them interviewed yet (their funnel conversion
	// is 0%, as that of any fresh batch)
	week := mustCST(t, "2026-06-02 10:00")
	bulkInterviews(t, env, c, 8, "通过", week)
	bulkInterviews(t, env, c, 4, "未通过", week)
	for i := 0; i < 10; i++ {
		repCand(t, env, candSpec{Job: job, By: by, Created: mustCST(t, "2026-06-03 11:00")})
	}
	w := repGet(t, env, testutil.Admin, "/weekly?week_start=2026-06-01")
	if got := signalCodes(t, w); got != "" {
		t.Errorf("no signal expected, got %s", jsonOf(w["signals"]))
	}
	if got := funnelCounts(t, w, "funnel"); got[0] != 10 || got[1] != 0 {
		t.Errorf("the funnel of this batch is 0%% at the interview level, and that is no alarm: %v", got)
	}
	// too few people to say anything: 2 of 7 passed is no signal either
	env.Exec(t, `DELETE FROM interviews WHERE appointment_time >= $1`, mustCST(t, "2026-06-01 00:00"))
	bulkInterviews(t, env, c, 2, "通过", week)
	bulkInterviews(t, env, c, 5, "未通过", week)
	if got := signalCodes(t, repGet(t, env, testutil.Admin, "/weekly?week_start=2026-06-01&fresh=1")); got != "" {
		t.Errorf("seven interviews are too few to judge: %s", got)
	}
}

// A month's baseline is the eight calendar months before it.
func TestMonthlySignals(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	// 5 resumes in each of the eight months Oct 2025 .. May 2026, none in June
	for _, m := range []string{"2025-10", "2025-11", "2025-12", "2026-01", "2026-02", "2026-03", "2026-04", "2026-05"} {
		for i := 0; i < 5; i++ {
			repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: mustCST(t, m+"-15 10:00")})
		}
	}
	repCand(t, env, candSpec{Job: job, By: "t-rep-own-a", Created: mustCST(t, "2025-09-15 10:00")}) // the ninth month back: not in the baseline
	m := repGet(t, env, testutil.Admin, "/monthly?month=2026-06")
	if got := signalCodes(t, m); got != "INTAKE_DROP" {
		t.Fatalf("signals: %s", jsonOf(m["signals"]))
	}
	if s := dig(t, m, "signals.0").(map[string]any); s["cur"] != 0.0 || s["base"] != 5.0 {
		t.Errorf("intake signal: %v", s)
	}
	if got := signalCodes(t, repGet(t, env, testutil.Admin, "/monthly?month=2026-05")); got != "" {
		t.Errorf("May had its five: %q", got)
	}
}

// A week or month that has not ended yet is partial: its few resumes so far are not a drop against full periods.
func TestUnfinishedPeriodRaisesNoIntakeDrop(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	monday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, -1)
	}
	// ten resumes in each of the eight weeks before this one, none yet in this one
	env.Exec(t, `INSERT INTO candidates (name, phone, job_id, created_by_user_id, resume_text, created_at, updated_at)
		SELECT 'old' || g, '135' || lpad(g::text, 8, '0'), $1, 't-rep-own-a', 'r', $2::timestamptz - ((g * 5 / 10) || ' days')::interval - interval '1 hour', $2::timestamptz FROM generate_series(1, 80) g`,
		job, monday)
	w := repGet(t, env, testutil.Admin, "/weekly?week_start="+monday.Format("2006-01-02"))
	if got := signalCodes(t, w); got != "" {
		t.Errorf("the week is not over, no intake drop: %s", jsonOf(w["signals"]))
	}
}
