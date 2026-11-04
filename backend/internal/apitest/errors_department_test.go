//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// skipUpdatesOf makes the database silently skip (as if the row had changed in between) every UPDATE of the
// department that changes only its sort_order, until the test ends. It stands in for a concurrent change that the
// code can only notice from the number of rows it updated.
func skipUpdatesOf(t *testing.T, env *testutil.Env, deptID int) {
	t.Helper()
	env.Exec(t, `CREATE FUNCTION test_skip_dept_order() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF OLD.id = `+itoa(deptID)+` AND NEW.parent_id IS NOT DISTINCT FROM OLD.parent_id AND NEW.sort_order <> OLD.sort_order THEN
				RETURN NULL;
			END IF;
			RETURN NEW;
		END $$`)
	env.Exec(t, `CREATE TRIGGER test_skip_dept_order BEFORE UPDATE ON departments FOR EACH ROW EXECUTE FUNCTION test_skip_dept_order()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER IF EXISTS test_skip_dept_order ON departments`)
		env.Exec(t, `DROP FUNCTION IF EXISTS test_skip_dept_order()`)
	})
}

func TestDepartmentErrorCodes(t *testing.T) {
	env := testutil.New(t)
	root, child, grandchild := env.DeptTree(t)
	leaf := env.Department(t, "Leaf", 0)
	busy := env.Department(t, "Busy", 0)
	env.Employee(t, "在部门", busy)
	buWithProject := env.Department(t, "BU-WithProject", 0)
	env.Exec(t, `INSERT INTO projects (client_id, name, status, bu_id) VALUES ($1, 'BU 下的项目', 'active', $2)`,
		env.Client(t, "C-BU"), buWithProject)
	gone := env.Department(t, "Gone", 0)
	env.Exec(t, `UPDATE departments SET deleted_at = NOW() WHERE id = $1`, gone)
	before := env.QueryInt(t, `SELECT count(*) FROM departments WHERE deleted_at IS NULL`)

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/departments", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/departments", body: map[string]any{"name": "x"}, status: 403, code: "FORBIDDEN"},
		{name: "name missing", method: "POST", path: "/api/departments", body: map[string]any{"parent_id": root},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "parent as text", method: "POST", path: "/api/departments", body: map[string]any{"name": "x", "parent_id": "root"},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "parent_id"}},
		{name: "unknown parent", method: "POST", path: "/api/departments", body: map[string]any{"name": "x", "parent_id": 999999},
			status: 404, code: "DEPARTMENT_PARENT_NOT_FOUND"},
		{name: "deleted parent", method: "POST", path: "/api/departments", body: map[string]any{"name": "x", "parent_id": gone},
			status: 404, code: "DEPARTMENT_PARENT_NOT_FOUND"},
		{name: "id not a number", method: "GET", path: "/api/departments/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown", method: "GET", path: "/api/departments/999999", status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "get deleted", method: "GET", path: "/api/departments/" + itoa(gone), status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "update unknown", method: "PUT", path: "/api/departments/999999", body: map[string]any{"name": "x"}, status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "update under itself", method: "PUT", path: "/api/departments/" + itoa(child), body: map[string]any{"parent_id": grandchild},
			status: 400, code: "DEPARTMENT_CYCLE"},
		{name: "update under unknown", method: "PUT", path: "/api/departments/" + itoa(leaf), body: map[string]any{"parent_id": 999999},
			status: 404, code: "DEPARTMENT_PARENT_NOT_FOUND"},
		{name: "move under itself", method: "PUT", path: "/api/departments/" + itoa(root) + "/move", body: map[string]any{"parent_id": child},
			status: 400, code: "DEPARTMENT_CYCLE"},
		{name: "move under unknown", method: "PUT", path: "/api/departments/" + itoa(leaf) + "/move", body: map[string]any{"parent_id": 999999},
			status: 404, code: "DEPARTMENT_PARENT_NOT_FOUND"},
		{name: "move unknown", method: "PUT", path: "/api/departments/999999/move", body: map[string]any{"parent_id": root}, status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "usage unknown", method: "GET", path: "/api/departments/999999/usage", status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "delete unknown", method: "DELETE", path: "/api/departments/999999", status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "delete with children", method: "DELETE", path: "/api/departments/" + itoa(root), status: 400, code: "DEPARTMENT_HAS_CHILDREN"},
		{name: "delete in use", method: "DELETE", path: "/api/departments/" + itoa(busy), status: 409, code: "DEPARTMENT_IN_USE",
			details: map[string]any{"reason": "department_in_use", "member_count": "1", "mapping_count": "0"}},
		// Projects are not handed over with the people: a BU that still carries them is not deleted or merged away.
		{name: "delete a BU with projects", method: "DELETE", path: "/api/departments/" + itoa(buWithProject), status: 409, code: "DEPARTMENT_HAS_PROJECTS",
			details: map[string]any{"count": "1"}},
		{name: "merge a BU with projects", method: "DELETE", path: "/api/departments/" + itoa(buWithProject) + "?move_to=" + itoa(leaf), status: 409, code: "DEPARTMENT_HAS_PROJECTS"},
		{name: "move a BU with projects under a department", method: "PUT", path: "/api/departments/" + itoa(buWithProject) + "/move",
			body: map[string]any{"parent_id": root}, status: 409, code: "DEPARTMENT_HAS_PROJECTS", details: map[string]any{"count": "1"}},
		{name: "merge into itself", method: "DELETE", path: "/api/departments/" + itoa(busy) + "?move_to=" + itoa(busy), status: 400, code: "DEPARTMENT_MERGE_INTO_SELF"},
		{name: "move_to not a number", method: "DELETE", path: "/api/departments/" + itoa(busy) + "?move_to=abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "move_to"}},
		{name: "move_to unknown", method: "DELETE", path: "/api/departments/" + itoa(busy) + "?move_to=999999", status: 404, code: "DEPARTMENT_MOVE_TARGET_NOT_FOUND"},
		{name: "move_to deleted", method: "DELETE", path: "/api/departments/" + itoa(busy) + "?move_to=" + itoa(gone), status: 404, code: "DEPARTMENT_MOVE_TARGET_NOT_FOUND"},
		{name: "reorder without items", method: "PUT", path: "/api/departments/reorder", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "items"}},
		{name: "reorder empty", method: "PUT", path: "/api/departments/reorder", body: map[string]any{"items": []any{}}, status: 400, code: "REORDER_NO_ITEMS"},
		{name: "reorder unknown", method: "PUT", path: "/api/departments/reorder",
			body:   map[string]any{"items": []any{map[string]any{"id": leaf, "sort_order": 3}, map[string]any{"id": 999999, "sort_order": 4}}},
			status: 404, code: "DEPARTMENT_NOT_FOUND"},
		{name: "import empty", method: "POST", path: "/api/departments/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},
	})

	// Reordering among the top-level departments keeps it a BU, so that move is still allowed.
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(buWithProject)+"/move", map[string]any{"parent_id": 0, "index": 0}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE parent_id IS NULL AND id = $1`, buWithProject); n != 1 {
		t.Error("reordering a BU moved it out of the top level")
	}

	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE deleted_at IS NULL`); n != before {
		t.Errorf("refused requests changed the departments: %d live, want %d", n, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND parent_id = $2`, child, root); n != 1 {
		t.Error("a refused move or update changed the tree")
	}
}

// A department that changes while it is being moved (seen as fewer rows updated than expected) is a 409 the user can
// act on, and the move is rolled back.
func TestDepartmentChangedDuringMoveIs409(t *testing.T) {
	f := newMoveFixture(t)
	// moving B1 under A puts it among A1 and A2, so their order is rewritten; A2's row "changes in between"
	skipUpdatesOf(t, f.env, f.a2)
	r := moveDept(t, f.env, testutil.Admin, f.b1, map[string]any{"parent_id": f.a, "index": 0})
	wantCoded(t, r, 409, "DEPARTMENT_CHANGED", nil)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1 AND parent_id = $2`, f.b1, f.b); n != 1 {
		t.Error("the refused move was not rolled back")
	}
}

// A department that disappears between the check and the write of a reorder is a 404, not a 500.
func TestDepartmentReorderRaceIs404(t *testing.T) {
	env := testutil.New(t)
	a, b := env.Department(t, "RA", 0), env.Department(t, "RB", 0)
	skipUpdatesOf(t, env, b)
	r := env.Do(t, testutil.Admin, "PUT", "/api/departments/reorder",
		map[string]any{"items": []any{map[string]any{"id": a, "sort_order": 5}, map[string]any{"id": b, "sort_order": 6}}})
	wantCoded(t, r, 404, "DEPARTMENT_NOT_FOUND", nil)
}

func TestDepartmentImportRowErrorCodes(t *testing.T) {
	env := testutil.New(t)
	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/departments/import", map[string]any{"rows": []any{
		map[string]any{"name": ""},
		map[string]any{"name": "孤儿", "parent_path": "不存在/也不存在"},
		map[string]any{"name": "顶层"},
	}}))
	byName := map[string]map[string]any{}
	for _, r := range rows {
		byName[r["name"].(string)] = r
	}
	wantRowError(t, byName[""], "DEPARTMENT_NAME_REQUIRED", "部门名称不能为空")
	wantRowError(t, byName["孤儿"], "DEPARTMENT_IMPORT_PARENT_NOT_FOUND", "找不到上级部门“不存在”")
	if d, _ := byName["孤儿"]["error_details"].(map[string]any); d["path"] != "不存在" {
		t.Errorf("error_details: %v", byName["孤儿"]["error_details"])
	}
	if byName["顶层"]["action"] != "created" {
		t.Errorf("a good row: %v", byName["顶层"])
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE name IN ('孤儿', '')`); n != 0 {
		t.Errorf("failed rows were written: %d", n)
	}
}

func TestDepartmentInternalErrorsDoNotLeak(t *testing.T) {
	env := testutil.New(t)
	const secret = "secret-dept-detail-4410"
	failNextWrite(t, env, "departments", secret)
	r := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": "x"})
	wantCoded(t, r, 500, "INTERNAL_ERROR", nil)
	noLeak(t, r, secret, "SQLSTATE", "failed to")

	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/departments/import", map[string]any{"rows": []any{map[string]any{"name": "y"}}}))
	wantRowError(t, rows[0], "IMPORT_ROW_FAILED", "该行导入失败")
	if s := rows[0]["error"].(string); s != "该行导入失败" {
		t.Errorf("row error %q", s)
	}
}
