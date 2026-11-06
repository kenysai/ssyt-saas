//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The two dimensions of data scope (doc/data-scope-design.md). Whose people a request reaches is data_scope
// (all | department | own); whose projects it reaches is project_data_scope (bu | own). They are set on the role
// separately, and neither implies the other: a BU leader reads their BU's projects but not the pay of the people
// borrowed into them, and a project manager reads their project's team without reading another BU's projects.

// roleWithScopes creates a role with both scopes and the given permissions.
func roleWithScopes(t *testing.T, env *testutil.Env, code, people, projects string, perms ...string) {
	t.Helper()
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, project_data_scope)
		VALUES ($1, $1, '', false, $2, $3) ON CONFLICT (code) DO UPDATE SET data_scope = $2, project_data_scope = $3`,
		code, people, projects)
	for _, p := range perms {
		env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
			WHERE r.code = $1 AND p.code = $2 ON CONFLICT DO NOTHING`, code, p)
	}
}

type projectScopeFixture struct {
	env                  *testutil.Env
	buA, teamA, buB, buC int
	me, peerA, outsiderB int // me and peerA sit in teamA (under buA); outsiderB sits in buB
	projA, projB, projC  int
}

// newProjectScopeFixture builds two BUs and a third one nobody belongs to, one project in each, and three people.
// The projects of bu A carry every member of bu B who is lent to them, which is how the cross-BU case looks.
func newProjectScopeFixture(t *testing.T) *projectScopeFixture {
	env := testutil.New(t)
	f := &projectScopeFixture{env: env}
	f.buA = env.Department(t, "BU-A", 0)
	f.teamA = env.Department(t, "Team-A", f.buA)
	f.buB = env.Department(t, "BU-B", 0)
	f.buC = env.Department(t, "BU-C", 0)

	f.me = env.Employee(t, "me", f.teamA)
	f.peerA = env.Employee(t, "peer-a", f.teamA)
	f.outsiderB = env.Employee(t, "outsider-b", f.buB)

	client := env.Client(t, "C")
	f.projA = env.Project(t, client, "P-A", "PA") // created in the first root department, which is buA
	f.projB = env.Project(t, client, "P-B", "PB")
	f.projC = env.Project(t, client, "P-C", "PC")
	env.Exec(t, `UPDATE projects SET bu_id = $1 WHERE id = $2`, f.buB, f.projB)
	env.Exec(t, `UPDATE projects SET bu_id = $1 WHERE id = $2`, f.buC, f.projC)
	return f
}

func (f *projectScopeFixture) projectNames(t *testing.T, who testutil.Identity) map[string]bool {
	t.Helper()
	r := f.env.Do(t, who, "GET", "/api/projects?page_size=100", nil)
	want(t, r, 200)
	out := map[string]bool{}
	for _, p := range listPage(t, r).Items {
		out[p["name"].(string)] = true
	}
	return out
}

func (f *projectScopeFixture) tenantRole(t *testing.T, code, people, projects string) testutil.Identity {
	t.Helper()
	roleWithScopes(t, f.env, code, people, projects,
		"project:view", "project:edit", "allocation:view", "allocation:edit", "allocation:withdraw",
		"employee:view", "report:view")
	return f.env.CreateUser(t, "u-"+code, f.me, code)
}

// A person who sits in a delivery department under a BU reads that BU's projects: the BU is the first kind='bu'
// ancestor of their main department, not their department itself.
func TestSubDepartmentSeesItsBusinessUnitsProjects(t *testing.T) {
	f := newProjectScopeFixture(t)
	who := f.tenantRole(t, "t_bu", "department", "bu")

	got := f.projectNames(t, who)
	if !got["P-A"] || got["P-B"] || got["P-C"] {
		t.Fatalf("projects of the BU: %v, want only P-A", got)
	}
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+itoa(f.projA), nil), 200)
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+itoa(f.projB), nil), 404)
}

// A BU leader answers for the BU they lead as well as the one they sit in; a person with no BU at all (a top-level
// department that is not a BU) reaches only the projects they own or manage, never every project.
func TestBULedershipAddsTheUnitsOneLeads(t *testing.T) {
	f := newProjectScopeFixture(t)
	f.env.Exec(t, `UPDATE departments SET leader_id = $1 WHERE id = $2`, f.me, f.buC)
	who := f.tenantRole(t, "t_lead", "department", "bu")

	got := f.projectNames(t, who)
	if !got["P-A"] || !got["P-C"] || got["P-B"] {
		t.Fatalf("projects of a BU leader: %v, want P-A and P-C", got)
	}
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+itoa(f.projC), nil), 200)
}

// project_data_scope 'own': only the projects one owns or manages, whatever BU they sit in. A role whose people
// scope is all has nothing to narrow (see doc/data-scope-design.md §3.6), so this is a limited role.
func TestOwnProjectScopeShowsOnlyTheProjectsOneIsOn(t *testing.T) {
	f := newProjectScopeFixture(t)
	who := f.tenantRole(t, "t_own_proj", "department", "own")
	f.env.Exec(t, `UPDATE projects SET bu_id = $1, project_manager_id = $2 WHERE id = $3`, f.buB, f.me, f.projB)
	f.env.Exec(t, `UPDATE projects SET owner_id = $1 WHERE id = $2`, f.me, f.projC)

	got := f.projectNames(t, who)
	if !got["P-B"] || !got["P-C"] || got["P-A"] {
		t.Fatalf("projects of an own-scoped role: %v, want P-B (manager) and P-C (owner) but not P-A", got)
	}
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+itoa(f.projA), nil), 404)
}

// A project outside the project scope answers 404 on every route about it: reading, logs, attachments, editing,
// changing its status and deleting it.
func TestProjectOutOfReachIsNotFoundEverywhere(t *testing.T) {
	f := newProjectScopeFixture(t)
	who := f.tenantRole(t, "t_guard", "department", "bu")
	id := itoa(f.projB)

	want(t, f.env.Do(t, who, "GET", "/api/projects/"+id, nil), 404)
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+id+"/logs", nil), 404)
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+id+"/attachments", nil), 404)
	want(t, f.env.Do(t, who, "PUT", "/api/projects/"+id, map[string]any{"name": "renamed"}), 404)
	want(t, f.env.Do(t, who, "PUT", "/api/projects/"+id+"/status", map[string]any{"status": "closed"}), 404)
	want(t, f.env.Do(t, who, "DELETE", "/api/projects/"+id, nil), 404)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM projects WHERE id = $1 AND name = 'P-B' AND status = 'active'`, f.projB); n != 1 {
		t.Fatal("a refused write must leave the project as it was")
	}
	// the project in reach keeps working, same account
	want(t, f.env.Do(t, who, "GET", "/api/projects/"+itoa(f.projA), nil), 200)
}

// Somebody lent from another BU shows on the project they were lent to, and nowhere else: not in the people view,
// not in their employee record, and their assignment cannot be changed by the receiving side.
func TestABorrowedMemberShowsOnTheProjectOnly(t *testing.T) {
	f := newProjectScopeFixture(t)
	env := f.env
	who := f.tenantRole(t, "t_lend", "department", "bu")
	a := env.Assignment(t, f.outsiderB, f.projA, 100, "2024-01-01", "")

	// project side: the team of the project carries them
	members := listPage(t, env.Do(t, who, "GET", "/api/allocations/assignments?project_id="+itoa(f.projA)+"&page_size=100", nil))
	if got := employeeIDs(members.Items); !got[f.outsiderB] {
		t.Fatalf("the project's team must carry the borrowed member: %v", got)
	}
	r := env.Do(t, who, "GET", "/api/allocations/project/"+itoa(f.projA)+"?month=2024-03", nil)
	want(t, r, 200)
	var monthly []map[string]any
	r.Decode(t, &monthly)
	if got := employeeIDs(monthly); !got[f.outsiderB] {
		t.Fatalf("the project's monthly view must carry the borrowed member: %v", got)
	}

	// people side: the resource page lists the people of the scope only
	if got := employeeIDs(listPage(t, env.Do(t, who, "GET", "/api/allocations/assignments?page_size=100", nil)).Items); got[f.outsiderB] {
		t.Fatalf("the resource page must not list a borrowed row nobody may act on: %v", got)
	}
	if got := f.monthlyEmployeesOf(t, who); got[f.outsiderB] {
		t.Fatalf("the people view must not list a borrowed member: %v", got)
	}
	want(t, env.Do(t, who, "GET", "/api/employees/"+itoa(f.outsiderB), nil), 404)
	want(t, env.Do(t, who, "GET", "/api/allocations/assignments/"+itoa(a), nil), 404)
	want(t, env.Do(t, who, "PUT", "/api/allocations/assignments/"+itoa(a), map[string]any{"allocation_pct": 50}), 404)
	want(t, env.Do(t, who, "POST", "/api/allocations/assignments/"+itoa(a)+"/leave", map[string]any{"leave_date": "2024-06-01"}), 404)
}

func (f *projectScopeFixture) monthlyEmployeesOf(t *testing.T, who testutil.Identity) map[int]bool {
	t.Helper()
	r := f.env.Do(t, who, "GET", "/api/allocations/monthly?month=2024-03", nil)
	want(t, r, 200)
	var rows []map[string]any
	r.Decode(t, &rows)
	return employeeIDs(rows)
}

// Adding somebody needs both dimensions: the person must be in reach and so must the project. Ending an assignment
// needs the person only — the side that lent somebody out keeps the power to take them back.
func TestAddingToAProjectNeedsTheProjectInReach(t *testing.T) {
	f := newProjectScopeFixture(t)
	env := f.env
	who := f.tenantRole(t, "t_join", "department", "bu")

	// own person, project in reach: allowed
	want(t, env.Do(t, who, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.peerA, "project_id": f.projA, "join_date": "2025-01-01", "allocation_pct": 100}), 201)
	// own person, project of another BU: refused, and it says "not found" rather than "forbidden"
	want(t, env.Do(t, who, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.peerA, "project_id": f.projB, "join_date": "2025-01-01", "allocation_pct": 100}), 404)

	// the same person lent to a project of another BU by somebody else: this side may still end it
	ended := env.Assignment(t, f.peerA, f.projB, 100, "2024-01-01", "")
	want(t, env.Do(t, who, "POST", "/api/allocations/assignments/"+itoa(ended)+"/leave", map[string]any{"leave_date": "2024-06-01"}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id = $1 AND leave_date IS NOT NULL`, ended); n != 1 {
		t.Fatal("ending an assignment is a write on the person, not on the project")
	}
}

// 'own' people scope means oneself, not everybody a project of the caller carries: owning one project used to open
// the whole company. The people already staffed on a project of the caller stay reachable — those rows are theirs
// to settle — and nobody else does.
func TestOwnPeopleScopeDoesNotOpenTheWholeCompany(t *testing.T) {
	f := newProjectScopeFixture(t)
	env := f.env
	who := f.tenantRole(t, "t_own_people", "own", "own")
	env.Exec(t, `UPDATE projects SET owner_id = $1 WHERE id = $2`, f.me, f.projA)
	teammate := env.Assignment(t, f.peerA, f.projA, 100, "2024-01-01", "")
	stranger := env.Assignment(t, f.outsiderB, f.projB, 100, "2024-01-01", "")

	if got := f.monthlyEmployeesOf(t, who); len(got) != 1 || !got[f.me] {
		t.Fatalf("own scope sees oneself only: %v", got)
	}
	// staffed on the caller's own project: reachable, so the percentages can be settled
	want(t, env.Do(t, who, "GET", "/api/allocations/assignments/"+itoa(teammate), nil), 200)
	// on somebody else's project of another BU: out of reach, although the caller owns a project
	want(t, env.Do(t, who, "GET", "/api/allocations/assignments/"+itoa(stranger), nil), 404)
	want(t, env.Do(t, who, "PUT", "/api/allocations/assignments/"+itoa(stranger), map[string]any{"allocation_pct": 50}), 404)
}
