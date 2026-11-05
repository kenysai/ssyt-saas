//go:build integration

package apitest

import (
	"sort"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func rolePermissions(t *testing.T, env *testutil.Env, role string) []string {
	t.Helper()
	rows, err := env.Pool.Query(t.Context(), `SELECT p.code FROM role_permissions rp
		JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
		WHERE r.code = $1 AND p.resource = 'recruit' ORDER BY p.code`, role)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

func sameSet(a, b []string) bool {
	a, b = append([]string{}, a...), append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The migration replaces hr:view / hr:edit by the recruit:* codes and carries the holders over.
func TestRecruitPermissionsMigration(t *testing.T) {
	env := testutil.New(t)
	if n := env.QueryInt(t, `SELECT count(*) FROM permissions WHERE code IN ('hr:view','hr:edit')`); n != 0 {
		t.Errorf("the old hr:* permissions are still there (%d)", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM permissions WHERE resource = 'recruit'`); n != 11 {
		t.Errorf("want 11 recruit:* permissions, got %d", n)
	}
	all := []string{"recruit:view", "recruit:edit", "recruit:offer", "recruit:manage-jobs", "recruit:export", "recruit:purge",
		"recruit:archive", "recruit:archive-view", "recruit:settings", "recruit:report", "recruit:report-hr"}
	if got := rolePermissions(t, env, "admin"); !sameSet(got, all) {
		t.Errorf("admin: %v", got)
	}
	// hr held hr:view + hr:edit: it keeps that reach and, since 000207, exports candidates and looks them up in
	// the historical library; the destructive and the settings codes stay with the director and the administrator.
	hr := []string{"recruit:view", "recruit:report", "recruit:edit", "recruit:offer", "recruit:manage-jobs",
		"recruit:export", "recruit:archive-view"}
	if got := rolePermissions(t, env, "hr"); !sameSet(got, hr) {
		t.Errorf("hr: %v, want %v", got, hr)
	}
	// the director owns recruiting: everything the administrator holds
	if got := rolePermissions(t, env, "hr_director"); !sameSet(got, all) {
		t.Errorf("hr_director: %v", got)
	}
	for _, other := range []string{"manager", "bu_leader", "employee", "project_manager", "administration", "finance"} {
		if got := rolePermissions(t, env, other); len(got) != 0 {
			t.Errorf("%s must not get recruitment permissions: %v", other, got)
		}
	}
	// 招聘是团队工作：任何带招聘角色的账号看同一个候选人池，hr 也一样（000224 把 000045 的 own 改了回来）
	var hrScope, dirScope, adminScope string
	for role, dst := range map[string]*string{"hr": &hrScope, "hr_director": &dirScope, "admin": &adminScope} {
		if err := env.Pool.QueryRow(t.Context(), `SELECT recruit_data_scope FROM roles WHERE code = $1`, role).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	if hrScope != "all" || dirScope != "all" || adminScope != "all" {
		t.Errorf("scopes hr=%s director=%s admin=%s", hrScope, dirScope, adminScope)
	}
	// the director is a system role with the same non-recruitment grants and menus as hr
	if n := env.QueryInt(t, `SELECT count(*) FROM roles WHERE code = 'hr_director' AND is_system`); n != 1 {
		t.Error("hr_director must be a system role")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM (
		SELECT p.code FROM role_permissions rp JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
		WHERE r.code = 'hr' AND p.resource <> 'recruit'
		EXCEPT
		SELECT p.code FROM role_permissions rp JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
		WHERE r.code = 'hr_director') x`); n != 0 {
		t.Errorf("hr_director lacks %d of hr's other permissions", n)
	}
}

// roles.recruit_data_scope is separate from roles.data_scope.
func TestRoleRecruitDataScope(t *testing.T) {
	env := testutil.New(t)
	code := "t-rec-scope-role"
	cleanup := func() { env.Exec(t, `DELETE FROM roles WHERE code = $1`, code) }
	cleanup()
	t.Cleanup(cleanup)

	body := map[string]any{"code": code, "name": "scope role", "menu_codes": []string{"menu:hr"}, "data_scope": "department"}
	r := env.Do(t, testutil.Admin, "POST", "/api/roles", body)
	want(t, r, 201)
	role := r.Map(t)
	id := idOf(role)
	if role["recruit_data_scope"] != "all" || role["data_scope"] != "department" {
		t.Fatalf("default recruit scope must be all and data_scope untouched: %v", role)
	}

	// invalid values are refused, on create and on update
	bad := map[string]any{"code": "t-rec-scope-bad", "name": "x", "menu_codes": []string{}, "recruit_data_scope": "self"}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/roles", bad), 400)
	if n := env.QueryInt(t, `SELECT count(*) FROM roles WHERE code = 't-rec-scope-bad'`); n != 0 {
		t.Error("the refused role was stored")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/roles/"+itoa(id), map[string]any{"recruit_data_scope": "ALL"}), 400)

	// changing it leaves data_scope alone, and the value is stored
	r = env.Do(t, testutil.Admin, "PUT", "/api/roles/"+itoa(id), map[string]any{"recruit_data_scope": "own"})
	want(t, r, 200)
	if m := r.Map(t); m["recruit_data_scope"] != "own" || m["data_scope"] != "department" {
		t.Fatalf("update: %v", m)
	}
	var rs, ds string
	if err := env.Pool.QueryRow(t.Context(), `SELECT recruit_data_scope, data_scope FROM roles WHERE id = $1`, id).Scan(&rs, &ds); err != nil {
		t.Fatal(err)
	}
	if rs != "own" || ds != "department" {
		t.Fatalf("stored recruit=%s data=%s", rs, ds)
	}
	// and the other way: changing data_scope leaves the recruitment scope alone
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/roles/"+itoa(id), map[string]any{"data_scope": "all"}), 200)
	r = env.Do(t, testutil.Admin, "GET", "/api/roles/"+itoa(id), nil)
	want(t, r, 200)
	if m := r.Map(t); m["recruit_data_scope"] != "own" || m["data_scope"] != "all" {
		t.Fatalf("get: %v", m)
	}

	// created with an explicit value
	body["code"], body["recruit_data_scope"] = code+"-2", "department"
	r = env.Do(t, testutil.Admin, "POST", "/api/roles", body)
	want(t, r, 201)
	if r.Map(t)["recruit_data_scope"] != "department" {
		t.Fatalf("create with scope: %v", r.Map(t))
	}
	env.Exec(t, `DELETE FROM roles WHERE code = $1`, code+"-2")

	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/roles", body), 401)
	want(t, env.Do(t, testutil.User("t-full"), "POST", "/api/roles", body), 403)
}
