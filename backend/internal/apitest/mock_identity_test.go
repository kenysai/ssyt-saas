//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func menusOf(t *testing.T, env *testutil.Env, who testutil.Identity) []string {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/auth/me/menus", nil)
	want(t, r, 200)
	var out struct {
		Menus []string `json:"menus"`
	}
	r.Decode(t, &out)
	return out.Menus
}

// The development mock token can act as a role: "mock-dev-token:<role code>" is an ordinary
// user holding just that role, with that role's real permissions and menus.
func TestMockTokenActsAsARole(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	finance := testutil.Token("mock-dev-token:finance")
	pm := testutil.Token("mock-dev-token:project_manager")

	// finance may manage sellers, a project manager may only look
	want(t, env.Do(t, finance, "POST", "/api/invoice-sellers", sellerBody("By finance")), 201)
	want(t, env.Do(t, pm, "POST", "/api/invoice-sellers", sellerBody("By pm")), 403)
	want(t, env.Do(t, pm, "GET", "/api/invoice-sellers", nil), 200)
	want(t, env.Do(t, pm, "POST", "/api/invoices", invoiceBody(seller, "2026-08-07")), 201)
	want(t, env.Do(t, finance, "GET", "/api/employees", nil), 200)          // the finance director costs the payroll
	want(t, env.Do(t, finance, "GET", "/api/reports/dashboard", nil), 200) // its menu shows the dashboard, so the page must load

	// the menus follow the role: the dashboard, the people and reports it costs, the projects it bills, the toolbox,
	// and the system settings - which hold the level rates and, for finance, nothing else
	fm := menusOf(t, env, finance)
	if !contains(fm, "menu:tools") || !contains(fm, "menu:dashboard") || !contains(fm, "menu:projects") ||
		!contains(fm, "menu:employees") || !contains(fm, "menu:reports") || !contains(fm, "menu:system-settings") {
		t.Fatalf("finance menus: %v", fm)
	}
	if pmm := menusOf(t, env, pm); !contains(pmm, "menu:projects") || !contains(pmm, "menu:tools") || contains(pmm, "menu:system-settings") {
		t.Fatalf("project manager menus: %v", pmm)
	}
	// the permission list follows too
	r := env.Do(t, finance, "GET", "/api/auth/me/permissions", nil)
	want(t, r, 200)
	var perms struct {
		Permissions []string `json:"permissions"`
	}
	r.Decode(t, &perms)
	if !contains(perms.Permissions, "invoice:void") || contains(perms.Permissions, "admin:all") {
		t.Fatalf("finance permissions: %v", perms.Permissions)
	}

	// the user a role acts as is created once and reused, and carries the role
	for i := 0; i < 3; i++ {
		want(t, env.Do(t, finance, "GET", "/api/invoice-sellers", nil), 200)
	}
	var users, links int
	if err := env.Pool.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM users WHERE id = 'mock_finance' AND auth_type = 'mock'),
		       (SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = 'mock_finance' AND r.code = 'finance')`,
	).Scan(&users, &links); err != nil {
		t.Fatal(err)
	}
	if users != 1 || links != 1 {
		t.Fatalf("mock user rows: users=%d role links=%d", users, links)
	}
	// and it is the invoice's author, with a readable name
	inv := env.Do(t, pm, "GET", "/api/invoices", nil)
	want(t, inv, 200)
	if got := listPage(t, inv).Items[0]["created_by_name"]; got != "Mock · 项目经理" {
		t.Fatalf("created_by_name = %v", got)
	}
}

func TestMockTokenStillMeansAdminAndRejectsUnknownRoles(t *testing.T) {
	env := testutil.New(t)
	env.InvoiceSeller(t, "Seller", true)

	// the plain token, a legacy suffix and the explicit admin role are all the administrator
	for _, tok := range []string{"mock-dev-token", "mock-dev-token-abc", "mock-dev-token:admin"} {
		want(t, env.Do(t, testutil.Token(tok), "POST", "/api/invoice-sellers", sellerBody("S-"+tok)), 201)
	}
	// a role that does not exist is not authenticated at all
	want(t, env.Do(t, testutil.Token("mock-dev-token:no_such_role"), "GET", "/api/invoice-sellers", nil), 401)
	want(t, env.Do(t, testutil.Token("mock-dev-token:"), "GET", "/api/invoice-sellers", nil), 200) // empty role = admin
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id LIKE 'mock_%'`); n != 0 {
		t.Fatalf("an unknown role must not create a user, found %d", n)
	}
}

func TestMockRolesListIsPublicInDevelopment(t *testing.T) {
	env := testutil.New(t)
	r := env.Do(t, testutil.Anonymous, "GET", "/api/auth/mock-roles", nil)
	want(t, r, 200)
	var roles []map[string]string
	r.Decode(t, &roles)
	codes := map[string]string{}
	for _, role := range roles {
		codes[role["code"]] = role["name"]
	}
	if codes["finance"] != "财务总监" || codes["project_manager"] != "项目经理" || codes["admin"] == "" {
		t.Fatalf("roles: %v", codes)
	}
}

// A role's description is optional in the table, and a role made without one used to break every read of
// the role list: scanning NULL into a string failed the request with a 500.
func TestRoleListToleratesARoleWithoutDescription(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO roles (code, name) VALUES ('no_desc', '没有描述的角色')
		ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name`)

	r := env.Do(t, testutil.Anonymous, "GET", "/api/auth/mock-roles", nil)
	want(t, r, 200)
	var roles []map[string]string
	r.Decode(t, &roles)
	found := false
	for _, role := range roles {
		if role["code"] == "no_desc" {
			found = true
			if role["name"] != "没有描述的角色" {
				t.Errorf("role name = %q", role["name"])
			}
		}
	}
	if !found {
		t.Error("the role without a description is missing from the list")
	}
}
