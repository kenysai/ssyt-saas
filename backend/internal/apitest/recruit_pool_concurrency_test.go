//go:build integration

package apitest

import (
	"sync"
	"testing"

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
