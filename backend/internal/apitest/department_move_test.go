//go:build integration

package apitest

import (
	"context"
	"reflect"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// childNames lists the names under a parent (0 = the top level) in the order the tree shows them.
func childNames(t *testing.T, env *testutil.Env, parent int) []string {
	t.Helper()
	var p any
	if parent > 0 {
		p = parent
	}
	rows, err := env.Pool.Query(context.Background(),
		`SELECT name FROM departments WHERE deleted_at IS NULL AND parent_id IS NOT DISTINCT FROM $1::int ORDER BY sort_order, name`, p)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func moveDept(t *testing.T, env *testutil.Env, who testutil.Identity, id int, body map[string]any) *testutil.Resp {
	t.Helper()
	return env.Do(t, who, "PUT", "/api/departments/"+itoa(id)+"/move", body)
}

type moveFixture struct {
	env                   *testutil.Env
	a, b, a1, a2, b1      int
	empInA1, parentOfA1ID int
}

// A > (A1, A2), B > (B1), each level ordered as named.
func newMoveFixture(t *testing.T) *moveFixture {
	env := testutil.New(t)
	f := &moveFixture{env: env}
	f.a = env.Department(t, "A", 0)
	f.b = env.Department(t, "B", 0)
	f.a1 = env.Department(t, "A1", f.a)
	f.a2 = env.Department(t, "A2", f.a)
	f.b1 = env.Department(t, "B1", f.b)
	for i, id := range []int{f.a, f.b} {
		env.Exec(t, `UPDATE departments SET sort_order=$2 WHERE id=$1`, id, i)
	}
	env.Exec(t, `UPDATE departments SET sort_order=0 WHERE id=$1`, f.a1)
	env.Exec(t, `UPDATE departments SET sort_order=1 WHERE id=$1`, f.a2)
	f.empInA1 = env.Employee(t, "in-A1", f.a1)
	return f
}

func TestDepartmentMoveToAnotherParent(t *testing.T) {
	f := newMoveFixture(t)

	// A1 moves under B, in front of B1; A keeps A2
	r := moveDept(t, f.env, testutil.Admin, f.a1, map[string]any{"parent_id": f.b, "index": 0})
	want(t, r, 200)
	if got := childNames(t, f.env, f.b); !reflect.DeepEqual(got, []string{"A1", "B1"}) {
		t.Fatalf("under B: %v", got)
	}
	if got := childNames(t, f.env, f.a); !reflect.DeepEqual(got, []string{"A2"}) {
		t.Fatalf("under A: %v", got)
	}

	// an index past the end puts it last; so does leaving the index out
	want(t, moveDept(t, f.env, testutil.Admin, f.a2, map[string]any{"parent_id": f.b, "index": 99}), 200)
	if got := childNames(t, f.env, f.b); !reflect.DeepEqual(got, []string{"A1", "B1", "A2"}) {
		t.Fatalf("index past the end: %v", got)
	}
	want(t, moveDept(t, f.env, testutil.Admin, f.a1, map[string]any{"parent_id": f.a}), 200)
	if got := childNames(t, f.env, f.a); !reflect.DeepEqual(got, []string{"A1"}) {
		t.Fatalf("no index: %v", got)
	}

	// to the top level, in front of everything
	want(t, moveDept(t, f.env, testutil.Admin, f.b1, map[string]any{"parent_id": nil, "index": 0}), 200)
	if got := childNames(t, f.env, 0); !reflect.DeepEqual(got, []string{"B1", "A", "B"}) {
		t.Fatalf("top level: %v", got)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM departments WHERE id=$1 AND parent_id IS NULL`, f.b1); n != 1 {
		t.Fatalf("B1 should have no parent")
	}
}

func TestDepartmentMoveWithinTheSameParentReorders(t *testing.T) {
	f := newMoveFixture(t)
	want(t, moveDept(t, f.env, testutil.Admin, f.a2, map[string]any{"parent_id": f.a, "index": 0}), 200)
	if got := childNames(t, f.env, f.a); !reflect.DeepEqual(got, []string{"A2", "A1"}) {
		t.Fatalf("A2 first: %v", got)
	}
	want(t, moveDept(t, f.env, testutil.Admin, f.a, map[string]any{"parent_id": nil, "index": 1}), 200)
	if got := childNames(t, f.env, 0); !reflect.DeepEqual(got, []string{"B", "A"}) {
		t.Fatalf("top level: %v", got)
	}
}

func TestDepartmentMoveRefusesWhatWouldBreakTheTree(t *testing.T) {
	f := newMoveFixture(t)
	before := childNames(t, f.env, 0)

	// into itself, and into its own descendant
	want(t, moveDept(t, f.env, testutil.Admin, f.a, map[string]any{"parent_id": f.a}), 400)
	want(t, moveDept(t, f.env, testutil.Admin, f.a, map[string]any{"parent_id": f.a2}), 400)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM departments WHERE id=$1 AND parent_id IS NULL`, f.a); n != 1 {
		t.Fatalf("a refused move changed the parent")
	}
	if got := childNames(t, f.env, 0); !reflect.DeepEqual(got, before) {
		t.Fatalf("a refused move changed the order: %v", got)
	}

	// unknown department, unknown parent, and a parent that has been deleted
	want(t, moveDept(t, f.env, testutil.Admin, 999999, map[string]any{"parent_id": f.a}), 404)
	want(t, moveDept(t, f.env, testutil.Admin, f.a1, map[string]any{"parent_id": 999999}), 404)
	gone := f.env.Department(t, "Gone", 0)
	f.env.Exec(t, `UPDATE departments SET deleted_at=now() WHERE id=$1`, gone)
	want(t, moveDept(t, f.env, testutil.Admin, f.a1, map[string]any{"parent_id": gone}), 404)
	// and a deleted department cannot be moved
	want(t, moveDept(t, f.env, testutil.Admin, gone, map[string]any{"parent_id": f.a}), 404)
}

func TestDepartmentMoveNeedsTheEditPermission(t *testing.T) {
	f := newMoveFixture(t)
	body := map[string]any{"parent_id": f.b, "index": 0}
	want(t, moveDept(t, f.env, testutil.Anonymous, f.a1, body), 401)
	want(t, moveDept(t, f.env, testutil.User("t-none"), f.a1, body), 403)
	if got := childNames(t, f.env, f.a); !reflect.DeepEqual(got, []string{"A1", "A2"}) {
		t.Fatalf("a refused request moved something: %v", got)
	}
	want(t, moveDept(t, f.env, testutil.User("t-full"), f.a1, body), 200)
}

// The people of a department are tied to the department itself, so they go wherever it goes, with everything below.
func TestDepartmentMoveTakesItsPeopleAlong(t *testing.T) {
	f := newMoveFixture(t)
	want(t, moveDept(t, f.env, testutil.Admin, f.a1, map[string]any{"parent_id": f.b}), 200)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id=$1 AND department_id=$2`, f.empInA1, f.a1); n != 1 {
		t.Fatalf("the person must stay in A1")
	}
	// a person in B (the new parent) is a person of B's tree, and so is the one who came along
	if n := f.env.QueryInt(t, `
		WITH RECURSIVE sub AS (SELECT id FROM departments WHERE id=$1 UNION ALL SELECT d.id FROM departments d JOIN sub ON d.parent_id=sub.id WHERE d.deleted_at IS NULL)
		SELECT count(*) FROM employee_departments ed JOIN sub ON sub.id=ed.department_id WHERE ed.employee_id=$2`, f.b, f.empInA1); n != 1 {
		t.Fatalf("the person must now be under B")
	}
}

// Editing a department must not reset what the edit form does not send: where it stands in the order, the free-text leader.
func TestDepartmentEditKeepsWhatTheFormDoesNotSend(t *testing.T) {
	env := testutil.New(t)
	d := env.Department(t, "X", 0)
	env.Exec(t, `UPDATE departments SET sort_order=7, department_leader='Someone', hide_dept=true WHERE id=$1`, d)

	r := env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(d), map[string]any{"name": "X2"})
	want(t, r, 200)
	var name, leader string
	var order int
	var hidden bool
	err := env.Pool.QueryRow(context.Background(), `SELECT name, COALESCE(department_leader,''), sort_order, hide_dept FROM departments WHERE id=$1`, d).Scan(&name, &leader, &order, &hidden)
	if err != nil {
		t.Fatal(err)
	}
	if name != "X2" || leader != "Someone" || order != 7 || !hidden {
		t.Fatalf("an edit that sends only a name changed more: name=%q leader=%q order=%d hidden=%v", name, leader, order, hidden)
	}

	// what is sent is applied, including clearing the flag
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(d), map[string]any{"name": "X2", "hide_dept": false}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id=$1 AND hide_dept=false AND sort_order=7`, d); n != 1 {
		t.Fatalf("an explicit hide_dept=false must apply, and the order must stay")
	}
}
