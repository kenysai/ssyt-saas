//go:build integration

package apitest

import (
	"net/url"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Where a person in the talent pool shows up and where not: not in the pipeline list, not on the board (the board
// asks for the pipeline statuses), not in the pending-onboarding overview, not blocking the deletion of the vacancy
// they came from; they do show in the calendar (an interview booked before they were saved is still an event),
// and a recycle-bin round trip leaves them in the pool.
func TestPoolCandidateVisibility(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "后端", team)

	stay := newCandidate(t, env, recA, "InPipeline", "13800000401", map[string]any{"job_id": job})
	boarded := newCandidate(t, env, recA, "Boarded", "13800000402", map[string]any{"job_id": job})
	// a pool candidate that was waiting to join before the pool refused those (an old row, made by SQL): not in the overview
	old := pendingOnboarding(t, env, "OldPending", "t-rec-a", job, bj(3))
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', job_id = NULL, reserved_at = now(), reserve_reason = 'old' WHERE id = $1`, old)
	_ = stay

	want(t, env.Do(t, recA, "POST", cpath(boarded, "/status"), map[string]any{"status": "面试中"}), 200)
	const when = "2026-06-01T10:00:00Z"
	iid := putInterview(t, env, boarded, when, "待面试", job)
	want(t, env.Do(t, recA, "POST", cpath(boarded, "/to-pool"), map[string]any{"reason": "later"}), 200)

	// the default list and the board's statuses
	if got := listNames(t, env, recA, ""); !sameStrings(got, []string{"InPipeline"}) {
		t.Errorf("pipeline list: %v", got)
	}
	board := "?status_in=" + url.QueryEscape(strings.Join([]string{"待审", "待约面", "面试中", "待录用", "待入职", "已入职", "淘汰"}, ","))
	if got := listNames(t, env, recA, board); !sameStrings(got, []string{"InPipeline"}) {
		t.Errorf("the board's query: %v", got)
	}
	if got := listNames(t, env, recA, "?scope=pool"); len(got) != 2 {
		t.Errorf("pool list: %v", got)
	}
	// the pending-onboarding overview
	if p := getOverview(t, env, recA, ""); p.Total != 0 || p.TotalCount != 0 {
		t.Errorf("the overview shows a pool candidate: %+v", itemNames(p))
	}
	// the calendar
	if got := calendarIDs(t, env, recA, rangePath("2026-06-01T00:00:00Z", "2026-06-02T00:00:00Z", "")); !sameInts(got, []int{iid}) {
		t.Errorf("the calendar must still show the interview booked before the candidate was saved: %v", got)
	}

	// the vacancy can be deleted while the pool candidate once hung on it (and, unlike a pipeline one, does not block)
	wantErr(t, env.Do(t, full, "DELETE", "/api/jobs/"+itoa(job), nil), 409, "RECRUIT_JOB_IN_USE") // InPipeline hangs on it
	want(t, env.Do(t, recA, "DELETE", cpath(stay, ""), nil), 204)
	want(t, env.Do(t, full, "DELETE", "/api/jobs/"+itoa(job), nil), 204)

	// recycle bin and back: still in the pool
	want(t, env.Do(t, recA, "DELETE", cpath(boarded, ""), nil), 204)
	if got := listNames(t, env, recA, "?scope=pool"); !sameStrings(got, []string{"OldPending"}) {
		t.Errorf("a trashed pool candidate is in the pool list: %v", got)
	}
	want(t, env.Do(t, recA, "POST", cpath(boarded, "/restore"), nil), 200)
	if cstr(t, env, boarded, "candidate_scope") != "pool" {
		t.Fatal("restored out of the pool")
	}
	if got := listNames(t, env, recA, "?scope=pool"); len(got) != 2 {
		t.Errorf("pool list after the restore: %v", got)
	}
}

// The pool is ordered by when people were saved ("saved N days"), either way, and the choice is validated.
func TestPoolListSortsByReservedAt(t *testing.T) {
	env := testutil.New(t)
	first := pooled(t, env, recA, "First", "13800000411", nil)
	second := pooled(t, env, recA, "Second", "13800000412", nil)
	third := pooled(t, env, recA, "Third", "13800000413", nil)
	// created in one order, saved in another
	env.Exec(t, `UPDATE candidates SET reserved_at = now() - interval '3 days' WHERE id = $1`, second)
	env.Exec(t, `UPDATE candidates SET reserved_at = now() - interval '1 day' WHERE id = $1`, first)
	env.Exec(t, `UPDATE candidates SET reserved_at = now() - interval '2 days' WHERE id = $1`, third)

	if got := listNames(t, env, recA, "?scope=pool&sort=reserved_desc"); !sameStrings(got, []string{"First", "Third", "Second"}) {
		t.Errorf("reserved_desc: %v", got)
	}
	if got := listNames(t, env, recA, "?scope=pool&sort=reserved_asc"); !sameStrings(got, []string{"Second", "Third", "First"}) {
		t.Errorf("reserved_asc: %v", got)
	}
	// created_desc is by creation, which is not the order of saving
	if got := listNames(t, env, recA, "?scope=pool&sort=created_desc"); !sameStrings(got, []string{"Third", "Second", "First"}) {
		t.Errorf("created_desc: %v", got)
	}
	wantErr(t, env.Do(t, recA, "GET", "/api/candidates?scope=pool&sort=reserved_sideways", nil), 400, "RECRUIT_INVALID_SORT")
}

// What the pool page and the "find people for this vacancy" dialog read from the list: the reserve fields and the
// fields the rule matching compares, only of the people inside the data scope, with the filters of the pool.
func TestPoolListCarriesTheFieldsOfMatchingAndKeepsTheScope(t *testing.T) {
	env := testutil.New(t)
	mine := pooled(t, env, recA, "Mine", "13800000421", map[string]any{"reason": "薪资未谈拢", "direction": "后端", "tags": []string{"Go", "K8s"}, "note": "以后联系"})
	env.Exec(t, `UPDATE candidates SET years_of_experience = 6, expected_salary = '25-30K', base_city = '上海',
		education = '{"highest_degree": "本科"}', age = 30 WHERE id = $1`, mine)
	theirs := pooled(t, env, recB, "Theirs", "13800000422", map[string]any{"direction": "前端"})
	_ = theirs

	r := env.Do(t, recA, "GET", "/api/candidates?scope=pool&sort=reserved_desc&page_size=500", nil)
	p := listPage(t, r)
	if p.Total != 1 || len(p.Items) != 1 {
		t.Fatalf("recA must see only its own pool: %v", names(p))
	}
	it := p.Items[0]
	if it["reserve_direction"] != "后端" || it["reserve_reason"] != "薪资未谈拢" || it["reserve_note"] != "以后联系" ||
		it["years_of_experience"].(float64) != 6 || it["expected_salary"] != "25-30K" || it["base_city"] != "上海" ||
		it["education"].(map[string]any)["highest_degree"] != "本科" || len(it["reserve_tags"].([]any)) != 2 ||
		it["reserved_at"] == nil || it["reserved_by_name"] == nil {
		t.Fatalf("the list item lacks what the matching needs: %v", it)
	}
	// the pool's filters (already built in M1) meet the data scope: a department or all-scope user sees both
	if got := listNames(t, env, recView, "?scope=pool&direction="+url.QueryEscape("前端")); !sameStrings(got, []string{"Theirs"}) {
		t.Errorf("direction filter: %v", got)
	}
	if got := listNames(t, env, recView, "?scope=pool&sort=reserved_desc"); !sameStrings(got, []string{"Theirs", "Mine"}) {
		t.Errorf("all scope: %v", got)
	}
	if got := listNames(t, env, recB, "?scope=pool&tag=Go"); len(got) != 0 {
		t.Errorf("a filter cannot widen the scope: %v", got)
	}
}
