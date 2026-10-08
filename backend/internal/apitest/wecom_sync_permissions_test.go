//go:build integration

package apitest

import (
	"strconv"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// stageOne stages a department and an employee change (create type) and returns their ids.
func stageBoth(t *testing.T, env *testutil.Env) (deptChange, empChange int) {
	t.Helper()
	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"新人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	deptChange, _, _, _ = pendingFor(t, env, "department", "1")
	empChange, _, _, _ = pendingFor(t, env, "employee", "newbie")
	return
}

func identities(t *testing.T, env *testutil.Env) (emp, dept, both, none testutil.Identity) {
	t.Helper()
	emp = env.CreateUser(t, "u-emp", 0, "t_sync_emp")
	dept = env.CreateUser(t, "u-dept", 0, "t_sync_dept")
	both = testutil.Admin
	none = env.CreateUser(t, "u-none", 0, "t_none")
	return
}

// Triggering a sync needs the permission of what it syncs: the employee sync is open to
// HR, the department sync is not.
func TestOnlyTheRightPermissionCanTriggerEachSync(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	emp, dept, admin, none := identities(t, env)

	cases := []struct {
		name   string
		who    testutil.Identity
		path   string
		wantOK bool
	}{
		{"employee-only user syncs employees", emp, "/api/wecom/sync/employees", true},
		{"employee-only user syncs departments", emp, "/api/wecom/sync/departments", false},
		{"department-only user syncs departments", dept, "/api/wecom/sync/departments", true},
		{"department-only user syncs employees", dept, "/api/wecom/sync/employees", false},
		{"administrator syncs departments", admin, "/api/wecom/sync/departments", true},
		{"administrator syncs employees", admin, "/api/wecom/sync/employees", true},
		{"a user with neither syncs employees", none, "/api/wecom/sync/employees", false},
		{"a user with neither syncs departments", none, "/api/wecom/sync/departments", false},
		{"anonymous syncs departments", testutil.Anonymous, "/api/wecom/sync/departments", false},
	}
	for _, c := range cases {
		resp := env.Do(t, c.who, "POST", c.path, nil)
		denied := resp.Status == 401 || resp.Status == 403
		if c.wantOK && denied {
			t.Errorf("%s: %s, want it allowed", c.name, resp)
		}
		if !c.wantOK && !denied {
			t.Errorf("%s: %s, want 401/403", c.name, resp)
		}
	}
}

// The combined "full" sync is gone: it mixed both kinds into one run and one queue.
func TestTheFullSyncRouteIsGone(t *testing.T) {
	env := testutil.New(t)
	if resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/full", nil); resp.Status != 404 {
		t.Errorf("POST /sync/full = %s, want 404", resp)
	}
}

// A change is reviewed with the permission of its own kind: HR can approve an employee
// change and must not be able to approve a department one by guessing its id.
func TestAChangeCanOnlyBeDecidedWithThePermissionOfItsType(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	emp, dept, _, none := identities(t, env)
	deptChange, empChange := stageBoth(t, env)
	approve := func(who testutil.Identity, id int) *testutil.Resp {
		return env.Do(t, who, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil)
	}

	// employee-only user: not the department change, and nothing changes
	if resp := approve(emp, deptChange); resp.Status != 404 {
		t.Errorf("employee-only user approving a department change = %s, want 404 (same as a missing change)", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE wx_dept_id = 1`); n != 0 {
		t.Fatalf("a department was created by a user who may not decide departments")
	}
	if resp := env.Do(t, emp, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(deptChange)+"/reject", nil); resp.Status != 404 {
		t.Errorf("employee-only user rejecting a department change = %s, want 404", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE id = $1 AND status = 'pending'`, deptChange); n != 1 {
		t.Errorf("a rejected-by-mistake department change left the queue")
	}
	// ...but their own kind works
	if resp := approve(emp, empChange); resp.Status != 200 {
		t.Errorf("employee-only user approving an employee change = %s, want 200", resp)
	}

	// department-only user: the mirror image
	if resp := approve(dept, empChange); resp.Status == 200 {
		t.Errorf("department-only user approving an employee change = %s, want it refused", resp)
	}
	if resp := approve(dept, deptChange); resp.Status != 200 {
		t.Errorf("department-only user approving a department change = %s, want 200", resp)
	}

	// a user with neither
	if resp := approve(none, deptChange); resp.Status != 403 && resp.Status != 404 {
		t.Errorf("a user with no sync permission approving = %s, want 403/404", resp)
	}
}

// Reading a single change is also by type; a forbidden one looks missing.
func TestAChangeCanOnlyBeReadWithThePermissionOfItsType(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	emp, dept, _, _ := identities(t, env)
	deptChange, empChange := stageBoth(t, env)
	get := func(who testutil.Identity, id int) int {
		return env.Do(t, who, "GET", "/api/wecom/sync/pending/"+strconv.Itoa(id), nil).Status
	}
	if got := get(emp, deptChange); got != 404 {
		t.Errorf("employee-only user reading a department change = %d, want 404", got)
	}
	if got := get(emp, empChange); got != 200 {
		t.Errorf("employee-only user reading an employee change = %d, want 200", got)
	}
	if got := get(dept, empChange); got != 404 {
		t.Errorf("department-only user reading an employee change = %d, want 404", got)
	}
	if got := get(dept, deptChange); got != 200 {
		t.Errorf("department-only user reading a department change = %d, want 200", got)
	}
}

// The queue shows each person only the kinds they may handle, and asking for a forbidden
// kind outright is refused.
func TestTheQueueIsLimitedToWhatTheUserMayHandle(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	emp, dept, admin, _ := identities(t, env)
	stageBoth(t, env)

	total := func(who testutil.Identity, query string) (int, int) {
		resp := env.Do(t, who, "GET", "/api/wecom/sync/pending?status=pending"+query, nil)
		if resp.Status != 200 {
			return resp.Status, 0
		}
		var l struct {
			Total int `json:"total"`
		}
		resp.Decode(t, &l)
		return 200, l.Total
	}
	if st, n := total(admin, ""); st != 200 || n != 2 {
		t.Errorf("administrator sees status=%d total=%d, want both kinds (2)", st, n)
	}
	if st, n := total(emp, ""); st != 200 || n != 1 {
		t.Errorf("employee-only user sees status=%d total=%d, want only the employee change (1)", st, n)
	}
	if st, n := total(dept, ""); st != 200 || n != 1 {
		t.Errorf("department-only user sees status=%d total=%d, want only the department change (1)", st, n)
	}
	if st, _ := total(emp, "&entity_type=department"); st != 403 {
		t.Errorf("employee-only user asking for departments = %d, want 403", st)
	}
	if st, _ := total(dept, "&entity_type=employee"); st != 403 {
		t.Errorf("department-only user asking for employees = %d, want 403", st)
	}
}

// "Approve all new" only approves the kinds the caller may decide.
func TestApproveAllNewOnlyAppliesWhatTheCallerMayDecide(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	emp, _, _, _ := identities(t, env)
	stageBoth(t, env)
	run := env.QueryInt(t, `SELECT max(sync_record_id) FROM wecom_sync_pending_changes WHERE entity_type = 'employee'`)

	// the employee run only contains employee changes, so it must apply there...
	resp := env.Do(t, emp, "POST", "/api/wecom/sync/pending/approve-all-new", map[string]any{"sync_record_id": run})
	if resp.Status != 200 {
		t.Fatalf("approve-all-new = %s", resp)
	}
	// ...and aimed at the department run it must apply nothing
	deptRun := env.QueryInt(t, `SELECT max(sync_record_id) FROM wecom_sync_pending_changes WHERE entity_type = 'department'`)
	env.Do(t, emp, "POST", "/api/wecom/sync/pending/approve-all-new", map[string]any{"sync_record_id": deptRun})
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE wx_dept_id IS NOT NULL`); n != 0 {
		t.Errorf("an employee-only user's approve-all created %d departments", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE entity_type='department' AND status='pending'`); n != 1 {
		t.Errorf("the department change should still be waiting for someone who may decide it")
	}
}

// The run history is limited the same way.
func TestTheRunHistoryIsLimitedToWhatTheUserMayHandle(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	emp, dept, admin, none := identities(t, env)
	stageBoth(t, env)

	types := func(who testutil.Identity) map[string]bool {
		resp := env.Do(t, who, "GET", "/api/wecom/sync/records", nil)
		if resp.Status != 200 {
			return nil
		}
		var rs []struct {
			SyncType string `json:"sync_type"`
		}
		resp.Decode(t, &rs)
		out := map[string]bool{}
		for _, r := range rs {
			out[r.SyncType] = true
		}
		return out
	}
	if got := types(emp); !got["employee"] || got["department"] {
		t.Errorf("employee-only user sees runs %v, want only employee runs", got)
	}
	if got := types(dept); !got["department"] || got["employee"] {
		t.Errorf("department-only user sees runs %v, want only department runs", got)
	}
	if got := types(admin); !got["employee"] || !got["department"] {
		t.Errorf("administrator sees runs %v, want both", got)
	}
	if resp := env.Do(t, none, "GET", "/api/wecom/sync/records", nil); resp.Status != 403 {
		t.Errorf("a user with no sync permission reading the history = %s, want 403", resp)
	}
}

// The employee page asks how many departments are linked so it can say "sync departments
// first". Anyone who may sync either kind may ask; nobody else.
func TestSyncStatusCountsLinkedRecordsAndIsPermissionGated(t *testing.T) {
	env := testutil.New(t)
	emp, dept, _, none := identities(t, env)
	d := env.Department(t, "研发", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 7 WHERE id = $1`, d)

	for name, who := range map[string]testutil.Identity{"employee-only": emp, "department-only": dept} {
		resp := env.Do(t, who, "GET", "/api/wecom/sync/status", nil)
		if resp.Status != 200 {
			t.Fatalf("%s user reading the status = %s", name, resp)
		}
		var st struct {
			LinkedDepartments int `json:"linked_departments"`
			LinkedEmployees   int `json:"linked_employees"`
		}
		resp.Decode(t, &st)
		if st.LinkedDepartments != 1 || st.LinkedEmployees != 0 {
			t.Errorf("%s user sees %+v, want 1 linked department and 0 linked employees", name, st)
		}
	}
	if resp := env.Do(t, none, "GET", "/api/wecom/sync/status", nil); resp.Status != 403 {
		t.Errorf("a user with no sync permission reading the status = %s, want 403", resp)
	}
	if resp := env.Do(t, testutil.Anonymous, "GET", "/api/wecom/sync/status", nil); resp.Status != 401 {
		t.Errorf("anonymous reading the status = %s, want 401", resp)
	}
}
