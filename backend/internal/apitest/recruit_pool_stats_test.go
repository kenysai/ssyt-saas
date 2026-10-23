//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/testutil"
)

type poolStatsBody struct {
	Total            int `json:"total"`
	MonthlyNew       int `json:"monthly_new"`
	MonthlyActivated int `json:"monthly_activated"`
}

func poolStats(t *testing.T, env *testutil.Env, who testutil.Identity) poolStatsBody {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/candidates/pool-stats", nil)
	want(t, r, 200)
	var out poolStatsBody
	r.Decode(t, &out)
	return out
}

// pooled creates a candidate as owner and puts it into the pool through the API.
func pooled(t *testing.T, env *testutil.Env, owner testutil.Identity, name, phone string, body map[string]any) int {
	t.Helper()
	id := newCandidate(t, env, owner, name, phone, nil)
	if body == nil {
		body = map[string]any{"reason": "later"}
	}
	want(t, env.Do(t, owner, "POST", cpath(id, "/to-pool"), body), 200)
	return id
}

// The three figures follow the recruitment data scope: two HR who each saved people see their own, a department
// manager the people of the department, a user with scope all everybody's.
func TestPoolStatsFollowTheDataScope(t *testing.T) {
	env := testutil.New(t)
	_, child, grand := env.DeptTree(t)
	peer := env.CreateUser(t, "u-peer", env.Employee(t, "Peer", grand), "t_rec_own")
	boss := env.CreateUser(t, "u-boss", env.Employee(t, "Boss", child), "t_rec_dept")
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)

	pooled(t, env, recA, "A1", "13800000301", nil)
	a2 := pooled(t, env, recA, "A2", "13800000302", nil)
	pooled(t, env, recB, "B1", "13800000303", nil)
	pooled(t, env, peer, "P1", "13800000304", nil)

	if got := poolStats(t, env, recA); got != (poolStatsBody{2, 2, 0}) {
		t.Errorf("recA (own): %+v", got)
	}
	if got := poolStats(t, env, recB); got != (poolStatsBody{1, 1, 0}) {
		t.Errorf("recB (own): %+v", got)
	}
	if got := poolStats(t, env, boss); got != (poolStatsBody{1, 1, 0}) {
		t.Errorf("the manager sees the department's people only: %+v", got)
	}
	if got := poolStats(t, env, full); got != (poolStatsBody{4, 4, 0}) {
		t.Errorf("scope all: %+v", got)
	}

	// an activation leaves the pool (total falls) and counts once for this month - for whoever may see the person
	want(t, env.Do(t, recA, "POST", cpath(a2, "/recommend"), map[string]any{"job_id": job}), 200)
	if got := poolStats(t, env, recA); got != (poolStatsBody{1, 1, 1}) {
		t.Errorf("recA after activating one: %+v", got)
	}
	if got := poolStats(t, env, recB); got != (poolStatsBody{1, 1, 0}) {
		t.Errorf("somebody else's activation is not recB's: %+v", got)
	}
	if got := poolStats(t, env, boss); got.MonthlyActivated != 0 {
		t.Errorf("an activation outside the department is not the manager's: %+v", got)
	}
	if got := poolStats(t, env, full); got != (poolStatsBody{3, 3, 1}) {
		t.Errorf("scope all after the activation: %+v", got)
	}
}

// People in the recycle bin are not in the pool; restored, they are again.
func TestPoolStatsLeaveOutTheRecycleBin(t *testing.T) {
	env := testutil.New(t)
	keep := pooled(t, env, recA, "Keep", "13800000311", nil)
	gone := pooled(t, env, recA, "Gone", "13800000312", nil)
	_ = keep
	want(t, env.Do(t, recA, "DELETE", cpath(gone, ""), nil), 204)
	if got := poolStats(t, env, recA); got != (poolStatsBody{1, 1, 0}) {
		t.Errorf("with one in the bin: %+v", got)
	}
	want(t, env.Do(t, recA, "POST", cpath(gone, "/restore"), nil), 200)
	if got := poolStats(t, env, recA); got != (poolStatsBody{2, 2, 0}) {
		t.Errorf("restored: %+v", got)
	}
}

// "This month" starts at 00:00 on the 1st in Beijing, which is 16:00 UTC the evening before: a person saved one
// minute before it is last month's, one saved at it is this month's; the same for an activation event.
func TestPoolStatsMonthStartsInBeijingTime(t *testing.T) {
	env := testutil.New(t)
	y, m, _ := time.Now().In(bizdate.Zone).Date()
	start := time.Date(y, m, 1, 0, 0, 0, 0, bizdate.Zone)

	before := pooled(t, env, recA, "Before", "13800000321", nil)
	at := pooled(t, env, recA, "At", "13800000322", nil)
	env.Exec(t, `UPDATE candidates SET reserved_at = $2 WHERE id = $1`, before, start.Add(-time.Minute))
	env.Exec(t, `UPDATE candidates SET reserved_at = $2 WHERE id = $1`, at, start)
	if got := poolStats(t, env, recA); got != (poolStatsBody{2, 1, 0}) {
		t.Errorf("monthly_new at the boundary: %+v (the minute before the month is not new)", got)
	}

	for _, ts := range []time.Time{start.Add(-time.Minute), start, start.Add(time.Hour)} {
		env.Exec(t, `INSERT INTO candidate_timeline_events (candidate_id, event_type, created_at) VALUES ($1, '从储备库激活到岗位', $2)`, at, ts)
	}
	if got := poolStats(t, env, recA).MonthlyActivated; got != 2 {
		t.Errorf("monthly_activated: %d, want the two events of this month", got)
	}
}

func TestPoolStatsPermissions(t *testing.T) {
	env := testutil.New(t)
	wantErr(t, env.Do(t, testutil.Anonymous, "GET", "/api/candidates/pool-stats", nil), 401, "UNAUTHORIZED")
	if r := env.Do(t, noPerm, "GET", "/api/candidates/pool-stats", nil); r.Status != 403 {
		t.Errorf("no permission: %s", r)
	}
	// view is enough
	if got := poolStats(t, env, recView); got != (poolStatsBody{}) {
		t.Errorf("an empty pool: %+v", got)
	}
}
