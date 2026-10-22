//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// 2026-06-01 02:00 UTC is 10:00 in Beijing.
const (
	apptUTC     = "2026-06-01T02:00:00Z"
	apptBeijing = "2026-06-01 10:00"
)

func ipath(cid int, suffix string) string { return cpath(cid, "/interviews"+suffix) }

// interviewBody is a valid schedule request, changed by extra.
func interviewBody(extra map[string]any) map[string]any {
	b := map[string]any{"appointment_time": apptUTC, "interviewer_name": "王成龙"}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

// addInterview schedules (or records) an interview as who and returns the answer.
func addInterview(t *testing.T, env *testutil.Env, who testutil.Identity, cid int, extra map[string]any) map[string]any {
	t.Helper()
	r := env.Do(t, who, "POST", ipath(cid, ""), interviewBody(extra))
	want(t, r, 201)
	return r.Map(t)
}

// candidateIn is a pipeline candidate of recA on a vacancy, put in the status (淘汰 gets its rejection fields).
func candidateIn(t *testing.T, env *testutil.Env, name, status string, jobID int) int {
	t.Helper()
	cid := env.Candidate(t, name, jobID, "t-rec-a")
	setStatus(t, env, cid, status)
	return cid
}

func setStatus(t *testing.T, env *testutil.Env, cid int, status string) {
	t.Helper()
	if status == "淘汰" {
		env.Exec(t, `UPDATE candidates SET current_status = '淘汰', rejection_reason = '先前淘汰', rejected_at = now(), rejected_by_user_id = 't-rec-a' WHERE id = $1`, cid)
		return
	}
	env.Exec(t, `UPDATE candidates SET current_status = $2, rejection_reason = NULL, rejection_note = NULL, rejected_at = NULL,
		rejected_by_user_id = NULL WHERE id = $1`, cid, status)
}

func statusOf(t *testing.T, env *testutil.Env, cid int) string {
	return cstr(t, env, cid, "current_status")
}

// interviewCount is how many interviews the candidate has in the database.
func interviewCount(t *testing.T, env *testutil.Env, cid int) int {
	t.Helper()
	return env.QueryInt(t, `SELECT count(*) FROM interviews WHERE candidate_id = $1`, cid)
}

// istr reads one text column of an interview ("" for NULL).
func istr(t *testing.T, env *testutil.Env, iid int, col string) string {
	t.Helper()
	var v *string
	if err := env.Pool.QueryRow(t.Context(), "SELECT "+col+"::text FROM interviews WHERE id = $1", iid).Scan(&v); err != nil {
		t.Fatalf("read %s of interview %d: %v", col, iid, err)
	}
	if v == nil {
		return ""
	}
	return *v
}

// wantEvents compares a candidate's timeline (oldest first) with [type, content, from, to, operator] rows.
func wantEvents(t *testing.T, env *testutil.Env, cid int, want [][5]string) {
	t.Helper()
	got := events(t, env, cid)
	if len(got) != len(want) {
		t.Fatalf("timeline of %d: want %v, got %v", cid, want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("timeline of %d, event %d: want %v, got %v", cid, i, want[i], got[i])
		}
	}
}

func sameInstant(t *testing.T, got any, want string) {
	t.Helper()
	g, ok := got.(string)
	if !ok {
		t.Fatalf("want a time %s, got %#v", want, got)
	}
	gt, err := time.Parse(time.RFC3339, g)
	if err != nil {
		t.Fatalf("time %q: %v", g, err)
	}
	wt, _ := time.Parse(time.RFC3339, want)
	if !gt.Equal(wt) {
		t.Fatalf("want the instant %s, got %s", want, g)
	}
}

func decodeList(t *testing.T, r *testutil.Resp) []map[string]any {
	t.Helper()
	var out []map[string]any
	r.Decode(t, &out)
	return out
}

// containsAny is true when body holds any of the texts.
func containsAny(body []byte, texts ...string) bool {
	for _, s := range texts {
		if strings.Contains(string(body), s) {
			return true
		}
	}
	return false
}
