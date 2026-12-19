//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// "My projects" is the work someone is responsible for or still on: the ones they own, the ones they manage, and the
// ones where their stint has not ended. Somebody else's project is not in it.
func TestProjectListCanBeNarrowedToMine(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "我的项目客户")

	me := env.Employee(t, "本人")
	other := env.Employee(t, "别人")

	owned := env.Project(t, client, "我负责的项目", "MINE-A")
	managed := env.Project(t, client, "我管理的项目", "MINE-B")
	staffed := env.Project(t, client, "我在里面的项目", "MINE-C")
	leftProject := env.Project(t, client, "我已离开的项目", "MINE-D")
	theirs := env.Project(t, client, "别人的项目", "MINE-E")

	env.Exec(t, `UPDATE projects SET owner_id = $2 WHERE id = $1`, owned, me)
	env.Exec(t, `UPDATE projects SET project_manager_id = $2 WHERE id = $1`, managed, me)
	env.Exec(t, `UPDATE projects SET owner_id = $2 WHERE id = $1`, theirs, other)

	assign := func(employeeID, projectID int, status string) {
		env.Exec(t, `INSERT INTO project_assignments (employee_id, project_id, status, join_date, allocation_pct)
			VALUES ($1, $2, $3, '2025-01-06', 100)`, employeeID, projectID, status)
	}
	assign(me, staffed, "active")
	assign(me, leftProject, "left")
	assign(me, theirs, "active") // staffed on somebody else's project: still mine to see

	// The caller is linked to `me`, so the server can resolve "mine" from the signed-in person.
	env.Exec(t, `UPDATE users SET employee_id = $1 WHERE id = 't-full'`, me)
	mine := testutil.User("t-full")

	var listed struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
		Total int `json:"total"`
	}
	env.Do(t, mine, "GET", "/api/projects?mine=1&page=1&page_size=50", nil).Decode(t, &listed)
	codes := map[string]bool{}
	for _, item := range listed.Items {
		codes[item.Code] = true
	}
	for _, want := range []string{"MINE-A", "MINE-B", "MINE-C", "MINE-E"} {
		if !codes[want] {
			t.Errorf("%s should be among my projects, got %v", want, codes)
		}
	}
	if codes["MINE-D"] {
		t.Error("a stint that ended is not my project any more")
	}

	// Without the flag the list is what it was: everything the caller may see.
	env.Do(t, mine, "GET", "/api/projects?page=1&page_size=50", nil).Decode(t, &listed)
	all := map[string]bool{}
	for _, item := range listed.Items {
		all[item.Code] = true
	}
	if !all["MINE-D"] {
		t.Error("the unfiltered list must still show every project")
	}
}
