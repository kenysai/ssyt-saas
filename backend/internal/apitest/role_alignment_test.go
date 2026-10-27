//go:build integration

package apitest

import (
	"context"
	"sort"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// 000207 lines the system roles up with what each of them is for, 000208 makes the finance role the finance
// director it already was in the running deployments, 000209 and 000210 take the pay away from the recruiter and
// give it a permission of its own. Roles are not reset between tests, so this checks grants
// only (never the absence of a role's other permissions).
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
	if !has("bu_leader", "employee:view-salary") || has("manager", "employee:view-salary") {
		t.Error("salary visibility must stay with bu_leader only")
	}

	// finance reconciles client billing against the project pages; it stays read-only there
	if !has("finance", "project:view") || has("finance", "project:edit") {
		t.Error("finance must read projects only")
	}
	if men := roleMenus("finance"); !contains(men, "menu:projects") {
		t.Errorf("finance must see the projects menu: %v", men)
	}

	// the finance director costs the payroll and reads the reports that tie it to its invoices, still read-only
	if !has("finance", "employee:view") || !has("finance", "employee:view-salary") || !has("finance", "report:view") {
		t.Error("the finance director must read the employees, their pay and the reports")
	}
	for _, perm := range []string{"employee:create", "employee:edit", "department:edit"} {
		if has("finance", perm) {
			t.Errorf("the finance director must not hold %s", perm)
		}
	}
	for _, men := range []string{"menu:employees", "menu:reports"} {
		if menus := roleMenus("finance"); !contains(menus, men) {
			t.Errorf("finance must see the %s menu: %v", men, menus)
		}
	}
	var name string
	if err := env.Pool.QueryRow(context.Background(), `SELECT name FROM roles WHERE code = 'finance'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "财务总监" {
		t.Errorf("the finance role is the finance director, got %q", name)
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
	// the recruiter onboards people - birth date, address, emergency contact - but never reads what anybody earns
	// (000209, split into its own permission by 000210)
	if !has("hr", "employee:view-sensitive") || has("hr", "employee:view-salary") {
		t.Error("hr reads the personal fields, not the pay")
	}
	if !has("hr_director", "employee:view-salary") {
		t.Error("hr_director must read the pay")
	}
	for _, perm := range []string{"department:edit", "wecom:sync-departments", "recruit:archive", "recruit:settings", "recruit:purge"} {
		if !has("hr_director", perm) {
			t.Errorf("hr_director must hold %s", perm)
		}
	}
}
