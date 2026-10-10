//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type menuEntry struct {
	Code  string     `json:"code"`
	Name  string     `json:"name"`
	Needs [][]string `json:"needs"`
}

func menuRegistry(t *testing.T, env *testutil.Env) []menuEntry {
	t.Helper()
	r := env.Do(t, testutil.Admin, "GET", "/api/menus", nil)
	want(t, r, 200)
	var out []menuEntry
	r.Decode(t, &out)
	return out
}

// Menu access (roles.menu_codes) and data access (role_permissions) are separate settings.
func TestMenuRegistryIsTheOneListOfMenus(t *testing.T) {
	env := testutil.New(t)
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/menus", nil), 401)
	want(t, env.Do(t, testutil.User("t-full"), "GET", "/api/menus", nil), 403)

	menus := menuRegistry(t, env)
	codes := map[string]bool{}
	for _, m := range menus {
		codes[m.Code] = true
		if m.Name == "" {
			t.Errorf("menu without a name: %v", m)
		}
	}
	for _, c := range []string{"menu:dashboard", "menu:employees", "menu:projects", "menu:allocation", "menu:hr", "menu:assets", "menu:reports", "menu:tools", "menu:system-settings"} {
		if !codes[c] {
			t.Errorf("the registry lacks %s", c)
		}
	}

	// every role in the database uses only registered menus (the migration moved the old codes over)
	rows, err := env.Pool.Query(context.Background(), `SELECT r.code, unnest(r.menu_codes) FROM roles r`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var role, code string
		if err := rows.Scan(&role, &code); err != nil {
			t.Fatal(err)
		}
		if !codes[code] {
			t.Errorf("role %s holds %s, which no menu uses", role, code)
		}
	}
	// and no menu code is kept as a permission any more
	if n := env.QueryInt(t, `SELECT count(*) FROM permissions WHERE resource = 'menu' OR code LIKE 'menu:%'`); n != 0 {
		t.Errorf("%d menu rows are still in permissions", n)
	}
}

func TestRoleMenusAreValidatedAndMenuCodesNeverBecomePermissions(t *testing.T) {
	env := testutil.New(t)
	// roles are not reset between tests: remove what this test makes, before and after
	dropRoles := func() {
		env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code IN ('t_bad','t_menus'))`)
		env.Exec(t, `DELETE FROM roles WHERE code IN ('t_bad','t_menus')`)
	}
	dropRoles()
	t.Cleanup(dropRoles)
	create := func(code string, menus []string) *testutil.Resp {
		return env.Do(t, testutil.Admin, "POST", "/api/roles", map[string]any{"code": code, "name": code, "menu_codes": menus, "data_scope": "all"})
	}
	// a code no menu uses is refused, on create and on update
	want(t, create("t_bad", []string{"menu:projects", "menu:settings"}), 400)
	r := create("t_menus", []string{"menu:projects", "menu:allocation"})
	want(t, r, 201)
	id := idOf(r.Map(t))
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/roles/"+itoa(id), map[string]any{"menu_codes": []string{"menu:nope"}}), 400)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/roles/"+itoa(id), map[string]any{"menu_codes": []string{"menu:projects", "menu:tools"}}), 200)

	// the permission editor writes data permissions only; menu codes sent along are dropped
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/roles/"+itoa(id)+"/permissions",
		map[string]any{"permission_codes": []string{"menu:projects", "project:view", "menu:tools"}}), 204)
	rows, err := env.Pool.Query(context.Background(),
		`SELECT p.code FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id WHERE rp.role_id = $1`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		got = append(got, c)
	}
	if len(got) != 1 || got[0] != "project:view" {
		t.Fatalf("stored permissions: %v, want only project:view", got)
	}
	// and the role's menus are untouched by saving its permissions
	role := env.Do(t, testutil.Admin, "GET", "/api/roles/"+itoa(id), nil)
	want(t, role, 200)
	menus, _ := role.Map(t)["menu_codes"].([]any)
	if len(menus) != 2 || menus[0] != "menu:projects" || menus[1] != "menu:tools" {
		t.Fatalf("saving permissions changed the role's menus: %v", menus)
	}
}

func TestAdminSeesEveryMenuAndTheMarkerPermission(t *testing.T) {
	env := testutil.New(t)
	menus := menusOf(t, env, testutil.Admin)
	if len(menus) != len(menuRegistry(t, env)) {
		t.Fatalf("admin menus: %v", menus)
	}
	r := env.Do(t, testutil.Admin, "GET", "/api/auth/me/permissions", nil)
	want(t, r, 200)
	var perms struct {
		Permissions []string `json:"permissions"`
	}
	r.Decode(t, &perms)
	if !contains(perms.Permissions, "admin:all") {
		t.Fatalf("admin permissions: %v", perms.Permissions)
	}
}
