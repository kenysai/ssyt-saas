//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func listNamesOf(t *testing.T, v any, path string) []string {
	t.Helper()
	var out []string
	for _, it := range dig(t, v, path).([]any) {
		out = append(out, it.(map[string]any)["name"].(string))
	}
	return out
}

// One Beijing day: the resumes entered on it (the pool apart), and the interviews booked for it by result. Held
// means passed, failed or no-show: a pending or undecided interview was not held.
func TestDailyReport(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "Go Engineer", team)
	const by = "t-rep-own-a"

	one := repCand(t, env, candSpec{Name: "First", Job: job, By: by, Created: cst(2026, 6, 10, 9, 0), Source: " Boss直聘 "})
	two := repCand(t, env, candSpec{Name: "Second", Job: job, By: by, Created: cst(2026, 6, 10, 18, 30)})
	pool := repCand(t, env, candSpec{Name: "Pooled", By: by, Pool: true, Created: cst(2026, 6, 10, 12, 0)})
	repCand(t, env, candSpec{Name: "EveBefore", Job: job, By: by, Created: cst(2026, 6, 9, 23, 59)})
	repCand(t, env, candSpec{Name: "MidnightAfter", Job: job, By: by, Created: cst(2026, 6, 11, 0, 0)})
	binned := repCand(t, env, candSpec{Name: "Binned", Job: job, By: by, Created: cst(2026, 6, 10, 10, 0), Deleted: true})
	env.Exec(t, `UPDATE candidates SET ai_match_score = 82 WHERE id = $1`, one)

	at := func(h, m int) time.Time { return cst(2026, 6, 10, h, m) }
	repInterview(t, env, one, ivSpec{At: at(10, 0), Result: "通过", Round: 1})
	repInterview(t, env, one, ivSpec{At: at(11, 0), Result: "未通过", Round: 2})
	repInterview(t, env, two, ivSpec{At: at(14, 0), Result: "爽约", Interviewer: "Zhao", Round: 1})
	repInterview(t, env, two, ivSpec{At: at(9, 30), Result: "爽约", Interviewer: "Qian", Round: 3})
	repInterview(t, env, two, ivSpec{At: at(15, 0), Result: "待定"})
	repInterview(t, env, two, ivSpec{At: at(16, 0), Result: "待面试", Interviewer: "Sun"})
	repInterview(t, env, pool, ivSpec{At: at(17, 0), Result: "通过"}) // an event of the day, though the person is in the pool now
	repInterview(t, env, binned, ivSpec{At: at(10, 0), Result: "通过"})
	repInterview(t, env, one, ivSpec{At: cst(2026, 6, 9, 23, 59), Result: "通过"}) // the day before
	repInterview(t, env, one, ivSpec{At: cst(2026, 6, 11, 0, 0), Result: "通过"})  // the day after

	d := repGet(t, env, testutil.Admin, "/daily?day=2026-06-10")
	if d["date"] != "2026-06-10" {
		t.Errorf("date: %v", d["date"])
	}
	for path, want := range map[string]float64{"new_resumes": 3, "new_pipeline": 2, "new_pool": 1, "passed_count": 2, "failed_count": 1, "no_show_count": 2, "pending_count": 1, "interviews_held": 5} {
		if got := num(t, d, path); got != want {
			t.Errorf("%s = %v, want %v: %s", path, got, want, jsonOf(d))
		}
	}
	// new resumes, newest first; the pool person has no vacancy
	if got := strings.Join(listNamesOf(t, d, "new_resume_candidates"), ","); got != "Second,Pooled,First" {
		t.Errorf("new resumes: %s", got)
	}
	first := dig(t, d, "new_resume_candidates.2").(map[string]any)
	if first["job_title"] != "Go Engineer" || first["source"] != "Boss直聘" || first["ai_score"].(float64) != 82 || first["phone"] == "" {
		t.Errorf("a new resume row: %v", first)
	}
	if dig(t, d, "new_resume_candidates.1.job_title") != nil {
		t.Error("the pool person has no vacancy")
	}
	// the no-shows, earliest first, with who interviewed and when
	if got := strings.Join(listNamesOf(t, d, "no_show_candidates"), ","); got != "Second,Second" {
		t.Errorf("no-shows: %s", got)
	}
	if dig(t, d, "no_show_candidates.0.interviewer") != "Qian" || num(t, d, "no_show_candidates.0.round") != 3 || dig(t, d, "no_show_candidates.1.interviewer") != "Zhao" {
		t.Errorf("no-show rows: %s", jsonOf(d["no_show_candidates"]))
	}
	if !strings.HasPrefix(dig(t, d, "no_show_candidates.0.appointment_time").(string), "2026-06-10T01:30:00Z") { // 09:30 Beijing
		t.Errorf("times are RFC 3339 UTC: %v", dig(t, d, "no_show_candidates.0.appointment_time"))
	}
	if got := listNamesOf(t, d, "pending_candidates"); len(got) != 1 || dig(t, d, "pending_candidates.0.interviewer") != "Sun" {
		t.Errorf("pending: %v", got)
	}
	if d["new_resume_candidates_truncated"] != false || d["pending_candidates_truncated"] != false || d["no_show_candidates_truncated"] != false {
		t.Errorf("nothing was cut: %s", jsonOf(d))
	}
}

// A day without anything is a report of zeros and empty lists, not nulls.
func TestDailyReportOfAQuietDay(t *testing.T) {
	env := testutil.New(t)
	d := repGet(t, env, testutil.Admin, "/daily?day=2026-06-10")
	for _, k := range []string{"new_resume_candidates", "pending_candidates", "no_show_candidates"} {
		if got, ok := d[k].([]any); !ok || len(got) != 0 {
			t.Errorf("%s should be [], got %v", k, d[k])
		}
	}
	if num(t, d, "new_resumes") != 0 || num(t, d, "interviews_held") != 0 {
		t.Errorf("%s", jsonOf(d))
	}
}

// The lists hold at most 200 rows and say so; the counts are of everything.
func TestDailyListsAreCappedAndSayso(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	env.Exec(t, `INSERT INTO candidates (name, phone, job_id, created_by_user_id, resume_text, created_at, updated_at)
		SELECT 'bulk' || g, '136' || lpad(g::text, 8, '0'), $1, 't-rep-own-a', 'r', $2::timestamptz, $2::timestamptz FROM generate_series(1, 201) g`, job, cst(2026, 6, 10, 10, 0))
	env.Exec(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, result, recorded_by_user_id)
		SELECT id, $1::timestamptz, 'X', '爽约', 't-rep-hr' FROM candidates`, cst(2026, 6, 10, 11, 0))
	d := repGet(t, env, testutil.Admin, "/daily?day=2026-06-10")
	if num(t, d, "new_resumes") != 201 || num(t, d, "no_show_count") != 201 {
		t.Fatalf("the counts are of everything: %v %v", d["new_resumes"], d["no_show_count"])
	}
	if len(d["new_resume_candidates"].([]any)) != 200 || d["new_resume_candidates_truncated"] != true ||
		len(d["no_show_candidates"].([]any)) != 200 || d["no_show_candidates_truncated"] != true || d["pending_candidates_truncated"] != false {
		t.Errorf("200 rows and a note: %d %v", len(d["new_resume_candidates"].([]any)), d["new_resume_candidates_truncated"])
	}
}
