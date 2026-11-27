//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A candidate who is waiting to join or has joined cannot be saved to the pool: 409, and nothing of the candidate
// moved (vacancy, status, scope, timeline). Every other status can go.
func TestToPoolRefusesPendingOnboardingAndOnboarded(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)

	for _, status := range []string{"待入职", "已入职"} {
		// both need an accepted offer first; a joined person's status is set straight here, because the API makes an
		// employee record the way into 已入职 (and this test only cares that the pool refuses either status)
		id := pendingOnboarding(t, env, "Blocked "+status, "t-rec-a", job, "2030-01-01")
		if status == "已入职" {
			env.Exec(t, `UPDATE candidates SET current_status = '已入职' WHERE id = $1`, id)
		}
		nEvents := len(events(t, env, id))

		wantErr(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{"reason": "later", "direction": "后端"}), 409, "RECRUIT_POOL_STATUS_BLOCKED")
		if cstr(t, env, id, "job_id") != itoa(job) || cstr(t, env, id, "current_status") != status || cstr(t, env, id, "candidate_scope") != "pipeline" ||
			cstr(t, env, id, "reserved_at") != "" || cstr(t, env, id, "reserve_reason") != "" {
			t.Fatalf("%s: the refused request moved the candidate", status)
		}
		if len(events(t, env, id)) != nEvents {
			t.Fatalf("%s: the refused request wrote an event", status)
		}
	}

	// with an accepted offer behind the status, the answer is the same
	id := pendingOnboarding(t, env, "With Offer", "t-rec-a", job, "2030-01-01")
	wantErr(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{}), 409, "RECRUIT_POOL_STATUS_BLOCKED")

	for i, status := range []string{"待审", "待约面", "面试中", "待录用"} {
		id := newCandidate(t, env, recA, "Free "+status, "1380000037"+itoa(i), map[string]any{"job_id": job})
		want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": status}), 200)
		want(t, env.Do(t, recA, "POST", cpath(id, "/to-pool"), map[string]any{}), 200)
		if cstr(t, env, id, "candidate_scope") != "pool" || cstr(t, env, id, "current_status") != status {
			t.Fatalf("%s: not pooled, or the status changed", status)
		}
	}
}

// Recommending (and activating) to a vacancy that has stopped hiring is refused with 409, for a pool candidate and
// for a rejected one: nothing moves, nothing is queued, nothing is written.
func TestRecommendRefusedToAClosedVacancy(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	open, closed := env.Job(t, "Open", team), env.Job(t, "Closed", team)
	env.Exec(t, `UPDATE job_vacancies SET status = '已结束' WHERE id = $1`, closed)

	pool := pooled(t, env, recA, "Pooled", "13800000381", map[string]any{"reason": "r", "direction": "后端", "tags": []string{"Go"}})
	rejected := newCandidate(t, env, recA, "Rejected", "13800000382", map[string]any{"job_id": open})
	want(t, env.Do(t, recA, "POST", cpath(rejected, "/status"), map[string]any{"status": "淘汰", "reason": "薪资差距"}), 200)

	for _, id := range []int{pool, rejected} {
		snapshot := [4]string{cstr(t, env, id, "candidate_scope"), cstr(t, env, id, "job_id"), cstr(t, env, id, "current_status"), cstr(t, env, id, "analysis_generation")}
		nEvents := len(events(t, env, id))
		wantErr(t, env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": closed}), 409, "RECRUIT_TARGET_JOB_CLOSED")
		now := [4]string{cstr(t, env, id, "candidate_scope"), cstr(t, env, id, "job_id"), cstr(t, env, id, "current_status"), cstr(t, env, id, "analysis_generation")}
		if now != snapshot {
			t.Fatalf("candidate %d moved: %v -> %v", id, snapshot, now)
		}
		if len(events(t, env, id)) != nEvents {
			t.Fatalf("candidate %d: a refused request wrote an event", id)
		}
		if cstr(t, env, id, "analysis_status") == "analyzing" {
			t.Fatalf("candidate %d was queued for analysis", id)
		}
	}
	if cstr(t, env, pool, "reserve_reason") != "r" || cstr(t, env, pool, "reserved_at") == "" {
		t.Fatal("the pool fields were cleared")
	}

	// a missing vacancy keeps its own answer, and an open one still works
	wantErr(t, env.Do(t, recA, "POST", cpath(pool, "/recommend"), map[string]any{"job_id": 99999}), 404, "RECRUIT_TARGET_JOB_NOT_FOUND")
	want(t, env.Do(t, recA, "POST", cpath(pool, "/recommend"), map[string]any{"job_id": open}), 200)
	if cstr(t, env, pool, "candidate_scope") != "pipeline" || cstr(t, env, pool, "job_id") != itoa(open) {
		t.Fatal("not activated on the open vacancy")
	}
}

// Activating a pool candidate that is out of the data scope is a 404 (the candidate is not confirmed to exist), and
// somebody without the edit permission gets a 403; the candidate stays in the pool either way.
func TestActivateOutsideScopeOrPermission(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	id := pooled(t, env, recA, "Theirs", "13800000391", nil)
	nEvents := len(events(t, env, id))

	wantErr(t, env.Do(t, recB, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if r := env.Do(t, recView, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job}); r.Status != 403 {
		t.Fatalf("view only: %s", r)
	}
	wantErr(t, env.Do(t, testutil.Anonymous, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job}), 401, "UNAUTHORIZED")
	if cstr(t, env, id, "candidate_scope") != "pool" || len(events(t, env, id)) != nEvents {
		t.Fatal("a refused activation changed the candidate")
	}
	// the owner can; so can a user with scope all
	want(t, env.Do(t, full, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job}), 200)
}

// The other way round: a pooled candidate cannot be moved to 待入职 or 已入职 either (it would be hired and reserved
// at once, counted by no vacancy). The refusal is made where the status is written, so no route bypasses it; the
// move to 淘汰 stays allowed.
func TestPooledCandidateCannotBeSetToPendingOnboardOrOnboarded(t *testing.T) {
	env := testutil.New(t)
	id := pooled(t, env, recA, "Pooled Guard", "13800000391", map[string]any{"reason": "r", "direction": "后端"})
	nEvents := len(events(t, env, id))

	for _, status := range []string{"待入职", "已入职"} {
		wantErr(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": status}), 409, "RECRUIT_POOL_STATUS_BLOCKED")
		if got := cstr(t, env, id, "current_status"); got == status || cstr(t, env, id, "candidate_scope") != "pool" {
			t.Fatalf("%s: the refused change was written (status %s)", status, got)
		}
		if len(events(t, env, id)) != nEvents {
			t.Fatalf("%s: the refused change wrote an event", status)
		}
	}
	want(t, env.Do(t, recA, "POST", cpath(id, "/status"), map[string]any{"status": "淘汰", "reason": "薪资差距"}), 200)
	if cstr(t, env, id, "current_status") != "淘汰" || cstr(t, env, id, "candidate_scope") != "pool" {
		t.Fatal("a pooled candidate could not be rejected")
	}
}
