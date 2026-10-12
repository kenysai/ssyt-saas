//go:build integration

package apitest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func deleteDept(t *testing.T, env *testutil.Env, who testutil.Identity, id int, query string) *testutil.Resp {
	t.Helper()
	return env.Do(t, who, "DELETE", "/api/departments/"+itoa(id)+query, nil)
}

func deptAlive(t *testing.T, env *testutil.Env, id int) bool {
	t.Helper()
	return env.QueryInt(t, `SELECT count(*) FROM departments WHERE id=$1 AND deleted_at IS NULL`, id) == 1
}

// deptRows lists the departments of an employee as "id:primary".
func deptRows(t *testing.T, env *testutil.Env, emp int) map[int]bool {
	t.Helper()
	rows, err := env.Pool.Query(context.Background(), `SELECT department_id, is_primary FROM employee_departments WHERE employee_id=$1`, emp)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int]bool{}
	for rows.Next() {
		var d int
		var p bool
		if err := rows.Scan(&d, &p); err != nil {
			t.Fatal(err)
		}
		out[d] = p
	}
	return out
}

func TestDepartmentDeleteEmptyOrMissing(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Empty", 0)
	want(t, deleteDept(t, env, testutil.Admin, d, ""), 204)
	if deptAlive(t, env, d) {
		t.Fatal("the department must be gone")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id=$1 AND deleted_at IS NOT NULL`, d); n != 1 {
		t.Fatal("a department is soft-deleted, not removed")
	}
	want(t, deleteDept(t, env, testutil.Admin, d, ""), 404)      // already deleted
	want(t, deleteDept(t, env, testutil.Admin, 999999, ""), 404) // never existed
}

func TestDepartmentDeleteRefusesWhileItHasSubDepartments(t *testing.T) {
	env := testutil.New(t)
	p := env.Department(t, "Parent", 0)
	env.Department(t, "Child", p)
	want(t, deleteDept(t, env, testutil.Admin, p, ""), 400)
	if !deptAlive(t, env, p) {
		t.Fatal("a refused delete removed the department")
	}
}

func TestDepartmentDeleteNeedsATargetForItsPeople(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Busy", 0)
	e1, e2 := env.Employee(t, "e1", d), env.Employee(t, "e2", d)
	env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES (55, $1, 'test')`, d)

	r := deleteDept(t, env, testutil.Admin, d, "")
	want(t, r, 409)
	var body struct {
		Error struct {
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Details["reason"] != "department_in_use" || body.Error.Details["member_count"] != "2" || body.Error.Details["mapping_count"] != "1" {
		t.Fatalf("the answer must say what is in the way: %v", body.Error.Details)
	}
	if !deptAlive(t, env, d) || len(deptRows(t, env, e1)) != 1 || len(deptRows(t, env, e2)) != 1 {
		t.Fatal("a refused delete changed something")
	}
}

func TestDepartmentDeleteDoesNotCountPeopleWhoAreGone(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Quiet", 0)
	gone := env.Employee(t, "gone", d)
	env.Exec(t, `UPDATE employees SET deleted_at=now() WHERE id=$1`, gone)
	want(t, deleteDept(t, env, testutil.Admin, d, ""), 204)
}

// Deleting with move_to hands over everything that pointed at the department, in one step.
func TestDepartmentDeleteMovingEverythingToAnother(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Old", 0)
	n := env.Department(t, "New", 0)
	x := env.Department(t, "Other", 0)

	e1 := env.Employee(t, "also-in-other", d, x) // primary in Old, plus Other
	e2 := env.Employee(t, "only-old", d)
	e3 := env.Employee(t, "already-in-new", d, n) // primary in Old, also in New
	env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES (55, $1, 'test')`, d)

	want(t, deleteDept(t, env, testutil.Admin, d, "?move_to="+itoa(n)), 204)

	if deptAlive(t, env, d) {
		t.Fatal("the old department must be gone")
	}
	if got := deptRows(t, env, e2); len(got) != 1 || !got[n] {
		t.Fatalf("only-old: %v", got)
	}
	// no duplicate row for someone who was in both, and the main department they had stays their main one
	if got := deptRows(t, env, e3); len(got) != 1 || !got[n] {
		t.Fatalf("already-in-new: %v (want one row, in New, as the main department)", got)
	}
	// someone with another department keeps it, and the main department moves along
	if got := deptRows(t, env, e1); len(got) != 2 || !got[n] || got[x] {
		t.Fatalf("also-in-other: %v (want New as main, Other as second)", got)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE department_id=$1`, d); n != 0 {
		t.Fatalf("rows still point at the deleted department: %d", n)
	}
	// the WeCom department it stood for now stands for the new one
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_department_map WHERE wx_dept_id=55 AND department_id=$1`, n); n != 1 {
		t.Fatalf("the mapping must follow")
	}
}

func TestDepartmentDeleteRefusesABadTarget(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Busy", 0)
	e := env.Employee(t, "e", d)
	gone := env.Department(t, "Gone", 0)
	env.Exec(t, `UPDATE departments SET deleted_at=now() WHERE id=$1`, gone)

	want(t, deleteDept(t, env, testutil.Admin, d, "?move_to="+itoa(d)), 400)    // itself
	want(t, deleteDept(t, env, testutil.Admin, d, "?move_to=999999"), 404)      // unknown
	want(t, deleteDept(t, env, testutil.Admin, d, "?move_to="+itoa(gone)), 404) // already deleted
	want(t, deleteDept(t, env, testutil.Admin, d, "?move_to=abc"), 400)         // not a number
	if !deptAlive(t, env, d) || len(deptRows(t, env, e)) != 1 {
		t.Fatal("a refused delete changed something")
	}
}

func TestDepartmentUsageAndPermissions(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "Busy", 0)
	env.Department(t, "Sub", d)
	env.Employee(t, "e", d)
	env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES (7, $1, 'test')`, d)

	r := env.Do(t, testutil.Admin, "GET", "/api/departments/"+itoa(d)+"/usage", nil)
	want(t, r, 200)
	m := r.Map(t)
	if m["member_count"] != 1.0 || m["mapping_count"] != 1.0 || m["child_count"] != 1.0 {
		t.Fatalf("usage: %v", m)
	}
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/departments/"+itoa(d)+"/usage", nil), 401)
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/departments/"+itoa(d)+"/usage", nil), 403)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/departments/999999/usage", nil), 404)

	want(t, deleteDept(t, env, testutil.Anonymous, d, ""), 401)
	want(t, deleteDept(t, env, testutil.User("t-none"), d, ""), 403)
}
