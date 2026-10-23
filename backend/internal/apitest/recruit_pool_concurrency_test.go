//go:build integration

package apitest

import (
	"sync"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Two requests activating the same pool candidate at once: exactly one wins, the other finds a candidate that is
// no longer in the pool. One activation event is written and the analysis is queued once (the candidate row is
// locked FOR UPDATE, so the two do not interleave).
func TestConcurrentActivationOfOnePoolCandidate(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	jobA, jobB := env.Job(t, "A", team), env.Job(t, "B", team)
	id := pooled(t, env, recA, "Race", "13800000395", nil)
	generation := env.QueryInt(t, `SELECT analysis_generation FROM candidates WHERE id = $1`, id)

	// The write that takes the candidate out of the pool is held up for half a second, so that the other requests
	// are certain to have read the candidate while it still is in the pool: only the row lock keeps them out.
	env.Exec(t, `CREATE FUNCTION test_slow_activation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(0.5); RETURN NEW; END $$`)
	env.Exec(t, `CREATE TRIGGER test_slow_activation BEFORE UPDATE ON candidates FOR EACH ROW
		WHEN (OLD.candidate_scope = 'pool' AND NEW.candidate_scope = 'pipeline') EXECUTE FUNCTION test_slow_activation()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER IF EXISTS test_slow_activation ON candidates`)
		env.Exec(t, `DROP FUNCTION IF EXISTS test_slow_activation()`)
	})

	const n = 6
	resp := make([]*testutil.Resp, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job := jobA
			if i%2 == 1 {
				job = jobB
			}
			resp[i] = env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job})
		}()
	}
	wg.Wait()
	ok := 0
	for _, r := range resp {
		switch r.Status {
		case 200:
			ok++
		case 400:
			wantErr(t, r, 400, "RECRUIT_RECOMMEND_NOT_ALLOWED")
		default:
			t.Fatalf("unexpected answer: %s", r)
		}
	}
	if ok != 1 {
		t.Fatalf("want exactly one 200 of %d, got %d", n, ok)
	}
	activations := 0
	for _, e := range events(t, env, id) {
		if e[0] == "从储备库激活到岗位" {
			activations++
		}
	}
	if activations != 1 {
		t.Fatalf("activation events: %d", activations)
	}
	if got := env.QueryInt(t, `SELECT analysis_generation FROM candidates WHERE id = $1`, id); got != generation+1 {
		t.Fatalf("the analysis was queued %d times", got-generation)
	}
	if cstr(t, env, id, "analysis_status") != "analyzing" || cstr(t, env, id, "candidate_scope") != "pipeline" {
		t.Fatal("the winner's activation is not in place")
	}
}

// recommendWhileJobRowIsHeld holds a change of the target vacancy open in a transaction of the test, sends a
// recommendation to it, waits until the request is blocked on the vacancy row (pg_stat_activity), then commits the
// change and returns the answer. Without the lock the request does not wait: it reads the old row and goes on.
func recommendWhileJobRowIsHeld(t *testing.T, env *testutil.Env, id, job int, change string) *testutil.Resp {
	t.Helper()
	tx, err := env.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), change, job); err != nil {
		t.Fatal(err)
	}
	done := make(chan *testutil.Resp, 1)
	go func() { done <- env.Do(t, recA, "POST", cpath(id, "/recommend"), map[string]any{"job_id": job}) }()
	deadline := time.Now().Add(10 * time.Second)
	for env.QueryInt(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		select {
		case r := <-done:
			t.Fatalf("the request did not wait for the vacancy row, it answered: %s", r)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the request never blocked on the vacancy row")
		}
		time.Sleep(20 * time.Millisecond) // polling a condition, not waiting a fixed time
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return <-done
}

// A vacancy that is closed while a recommendation to it is in flight does not receive the candidate: the check
// of "is it still hiring" holds the row, so the request waits for the closing and then answers 409.
func TestRecommendWaitsForAVacancyBeingClosed(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "Closing", team)
	id := pooled(t, env, recA, "Closing Race", "13800000396", nil)

	r := recommendWhileJobRowIsHeld(t, env, id, job, `UPDATE job_vacancies SET status = '已结束' WHERE id = $1`)
	wantErr(t, r, 409, "RECRUIT_TARGET_JOB_CLOSED")
	if cstr(t, env, id, "candidate_scope") != "pool" || cstr(t, env, id, "job_id") != "" {
		t.Fatal("the candidate was put on a vacancy that had stopped hiring")
	}
}

// A vacancy deleted while a recommendation to it is in flight answers 409 (it is no longer open), not a 500 from the
// foreign key, and the candidate stays where it was.
func TestRecommendToAVacancyBeingDeletedIsNotAServerError(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "Vanishing", team)
	id := pooled(t, env, recA, "Vanishing Race", "13800000397", nil)

	r := recommendWhileJobRowIsHeld(t, env, id, job, `DELETE FROM job_vacancies WHERE id = $1`)
	wantErr(t, r, 409, "RECRUIT_TARGET_JOB_CLOSED")
	if cstr(t, env, id, "candidate_scope") != "pool" || cstr(t, env, id, "job_id") != "" {
		t.Fatal("the candidate moved")
	}
}
