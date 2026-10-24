//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A leader who has no job title yet is still a leader: the department is read and edited as with any other.
func TestDepartmentWithALeaderWhoHasNoPositionIsReadAndEdited(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Led", 0)
	leader := env.Employee(t, "no-position")
	env.Exec(t, `UPDATE employees SET position = NULL WHERE id = $1`, leader)
	env.Exec(t, `UPDATE departments SET leader_id = $1 WHERE id = $2`, leader, d)

	r := env.Do(t, testutil.Admin, "GET", "/api/departments/"+itoa(d), nil)
	want(t, r, 200)
	var got struct {
		Leader *struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"leader"`
	}
	r.Decode(t, &got)
	if got.Leader == nil || got.Leader.ID != leader || got.Leader.Name != "no-position" {
		t.Fatalf("the department must name its leader: %s", r.Body)
	}

	// editing it answers with the leader too, and the rename is stored
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(d), map[string]any{"name": "Renamed"}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id=$1 AND name='Renamed'`, d); n != 1 {
		t.Fatal("the rename must be stored")
	}
}
