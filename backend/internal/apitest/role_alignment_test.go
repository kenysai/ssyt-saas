//go:build integration

package apitest

import (
	"context"
	"sort"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// 000207 lines the system roles up with what each of them is for. Roles are not reset between tests, so this
// checks grants only (never the absence of a role's other permissions).
func TestSystemRoleAlignment(t *testing.T) {
	env := testutil.New(t)

	has := func(role, perm string) bool {
		return env.QueryInt(t, `SELECT count(*) FROM role_permissions rp
			JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
			WHERE r.code = $1 AND p.code = $2`, role, perm) == 1
	}
	roleMenus := func(role string) []string {
		rows, err := env.Pool.Query(context.Background(), `SELECT unnest(menu_codes) FROM roles WHERE code = $1`, role)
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
		sort.Strings(out)
		return out
	}

	// an organization lead leads projects and people, it does not create or delete departments or people
	for _, role := range []string{"manager", "bu_leader"} {
		for _, perm := range []string{"department:edit", "employee:create"} {
			if has(role, perm) {
				t.Errorf("%s must not hold %s", role, perm)
			}
		}
		// it still reads and changes its people, and staffs its projects
		for _, perm := range []string{"employee:view", "employee:edit", "project:view", "allocation:edit"} {
			if !has(role, perm) {
				t.Errorf("%s lost %s", role, perm)
			}
		}
	}
	// the business line keeps its salary visibility, the department manager does not
	if !has("bu_leader", "employee:view-sensitive") || has("manager", "employee:view-sensitive") {
		t.Error("salary visibility must stay with bu_leader only")
	}

	// finance reconciles client billing against the project pages; it stays read-only there
	if !has("finance", "project:view") || has("finance", "project:edit") {
		t.Error("finance must read projects only")
	}
	if men := roleMenus("finance"); !contains(men, "menu:projects") {
		t.Errorf("finance must see the projects menu: %v", men)
	}

	// HR keeps the organization (the director writes it) and owns recruiting
	for _, role := range []string{"hr", "hr_director"} {
		if men := roleMenus(role); !contains(men, "menu:departments") {
			t.Errorf("%s must see the departments menu: %v", role, men)
		}
		if !has(role, "recruit:archive-view") || !has(role, "recruit:export") {
			t.Errorf("%s must read the archive and export candidates", role)
		}
	}
	if has("hr", "department:edit") || has("hr", "wecom:sync-departments") {
		t.Error("hr reads the organization; writing it is the director's")
	}
	for _, perm := range []string{"department:edit", "wecom:sync-departments", "recruit:archive", "recruit:settings", "recruit:purge"} {
		if !has("hr_director", perm) {
			t.Errorf("hr_director must hold %s", perm)
		}
	}
}
