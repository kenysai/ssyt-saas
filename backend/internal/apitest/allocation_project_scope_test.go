//go:build integration

package apitest

import (
	"strconv"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// scopeTestUser seeds the caller for these tests: a known-good account (t-full) that can see projects and
// employees but holds none of the allocation permissions, linked to the employee who runs the project.
func scopeTestUser(t *testing.T, env *testutil.Env, employeeID int) testutil.Identity {
	t.Helper()
	env.Exec(t, `UPDATE users SET employee_id = $1 WHERE id = 't-full'`, employeeID)
	env.Exec(t, `DELETE FROM role_permissions rp USING permissions p
		WHERE p.id = rp.permission_id AND p.code LIKE 'allocation:%'
		  AND rp.role_id IN (SELECT role_id FROM user_roles WHERE user_id = 't-full')`)
	return testutil.User("t-full")
}

// A project's own people are managed where the project is: its owner (or its project manager) may read and change
// that project's staffing without holding the global allocation permissions. Nothing else widens — another
// project is refused, listing without naming a project is refused, and withdrawal still needs its own permission.
func TestAllocationIsOpenToTheProjectsOwner(t *testing.T) {
	env := testutil.New(t)

	dept := env.Department(t, "范围部", 0)
	ownerEmp := env.Employee(t, "负责人甲", dept)
	otherEmp := env.Employee(t, "负责人乙", dept)
	member := env.Employee(t, "项目成员", dept)
	outsider := env.Employee(t, "外人", dept)
	newcomer := env.Employee(t, "新人", dept)
	client := env.Client(t, "范围客户")
	mine := env.Project(t, client, "我的项目", "SCOPE-A")
	theirs := env.Project(t, client, "别人的项目", "SCOPE-B")
	env.Exec(t, `UPDATE projects SET owner_id = $2 WHERE id = $1`, mine, ownerEmp)
	env.Exec(t, `UPDATE projects SET owner_id = $2 WHERE id = $1`, theirs, otherEmp)
	owner := scopeTestUser(t, env, ownerEmp)

	// The fixtures are written by the administrator, who holds everything.
	join := func(empID, projectID int) int {
		body := map[string]any{"employee_id": empID, "project_id": projectID, "join_date": "2025-01-06", "allocation_pct": 100}
		if resp := env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", body); resp.Status/100 != 2 {
			t.Fatalf("fixture assignment on project %d: status %d, body %s", projectID, resp.Status, resp.Body)
		}
		return env.QueryInt(t, `SELECT max(id) FROM project_assignments WHERE project_id = $1`, projectID)
	}
	mineAssignment := join(member, mine)
	theirsAssignment := join(outsider, theirs)

	at := func(id int) string { return "/api/allocations/assignments/" + strconv.Itoa(id) }
	ok := func(name string, r *testutil.Resp) {
		t.Helper()
		if r.Status/100 != 2 {
			t.Errorf("%s: status %d, body %s", name, r.Status, r.Body)
		}
	}

	// Reading: the owner sees their own project's people, and only theirs.
	ok("owner lists their project", env.Do(t, owner, "GET", "/api/allocations/assignments?project_id="+strconv.Itoa(mine), nil))
	wantErr(t, env.Do(t, owner, "GET", "/api/allocations/assignments?project_id="+strconv.Itoa(theirs), nil), 403, "FORBIDDEN")
	// Without naming a project there is nothing to be owner of: that list is cross-project and keeps its permission.
	wantErr(t, env.Do(t, owner, "GET", "/api/allocations/assignments", nil), 403, "FORBIDDEN")
	ok("owner reads their assignment", env.Do(t, owner, "GET", at(mineAssignment), nil))
	wantErr(t, env.Do(t, owner, "GET", at(theirsAssignment), nil), 403, "FORBIDDEN")

	// Writing: joining and adjusting inside their project, refused outside it.
	ok("owner joins their project", env.Do(t, owner, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": newcomer, "project_id": mine, "join_date": "2025-02-03", "allocation_pct": 50,
	}))
	wantErr(t, env.Do(t, owner, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": member, "project_id": theirs, "join_date": "2025-02-03", "allocation_pct": 50,
	}), 403, "FORBIDDEN")
	ok("owner adjusts their assignment", env.Do(t, owner, "PUT", at(mineAssignment), map[string]any{"allocation_pct": 80}))
	wantErr(t, env.Do(t, owner, "PUT", at(theirsAssignment), map[string]any{"allocation_pct": 80}), 403, "FORBIDDEN")

	// Ownership does not hand out the rest of the module: withdrawal keeps its own permission.
	wantErr(t, env.Do(t, owner, "POST", at(mineAssignment)+"/withdraw", map[string]any{"reason": "离开"}), 403, "FORBIDDEN")

	// The global permission still does everything it did.
	ok("admin lists any project", env.Do(t, testutil.Admin, "GET", "/api/allocations/assignments?project_id="+strconv.Itoa(mine), nil))
	ok("admin adjusts any assignment", env.Do(t, testutil.Admin, "PUT", at(theirsAssignment), map[string]any{"allocation_pct": 70}))
}

// The project manager is the other person who runs the project, so the same scope applies to them.
func TestAllocationIsOpenToTheProjectsManager(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "经理部", 0)
	pmEmp := env.Employee(t, "项目经理", dept)
	member := env.Employee(t, "成员", dept)
	client := env.Client(t, "经理客户")
	project := env.Project(t, client, "经理的项目", "SCOPE-PM")
	env.Exec(t, `UPDATE projects SET project_manager_id = $2 WHERE id = $1`, project, pmEmp)
	pm := scopeTestUser(t, env, pmEmp)

	if resp := env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": member, "project_id": project, "join_date": "2025-01-06", "allocation_pct": 100,
	}); resp.Status/100 != 2 {
		t.Fatalf("fixture assignment: status %d, body %s", resp.Status, resp.Body)
	}
	if resp := env.Do(t, pm, "GET", "/api/allocations/assignments?project_id="+strconv.Itoa(project), nil); resp.Status/100 != 2 {
		t.Errorf("project manager lists their project: status %d, body %s", resp.Status, resp.Body)
	}
	newcomer := env.Employee(t, "新人", dept)
	if resp := env.Do(t, pm, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": newcomer, "project_id": project, "join_date": "2025-03-03", "allocation_pct": 50,
	}); resp.Status/100 != 2 {
		t.Errorf("project manager joins their project: status %d, body %s", resp.Status, resp.Body)
	}
}
