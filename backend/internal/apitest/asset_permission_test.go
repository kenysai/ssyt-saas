//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The asset API checks the asset:* permissions route by route; it no longer lets two roles in by name.
func TestAssetRoutesFollowThePermissions(t *testing.T) {
	env := testutil.New(t)
	asset := map[string]any{"name": "Laptop 1", "asset_type": "laptop"}

	// a role made in the role editor with just asset:view
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_asset_view','t_asset_view','',false,'all') ON CONFLICT (code) DO NOTHING`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id)
		SELECT r.id, p.id FROM roles r, permissions p WHERE r.code='t_asset_view' AND p.code='asset:view'
		AND NOT EXISTS (SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id)`)
	viewer := env.CreateUser(t, "u-asset-view", 0, "t_asset_view")
	admin := env.CreateUser(t, "u-administration", 0, "administration") // asset:view/create/edit/delete from the migration
	hr := env.CreateUser(t, "u-hr", 0, "hr")                            // no asset permission at all

	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/assets", nil), 401)
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/assets", nil), 403)
	want(t, env.Do(t, hr, "GET", "/api/assets", nil), 403)

	// administration keeps what it could always do
	r := env.Do(t, admin, "POST", "/api/assets", asset)
	want(t, r, 201)
	id := idOf(r.Map(t))
	want(t, env.Do(t, admin, "GET", "/api/assets", nil), 200)
	want(t, env.Do(t, admin, "PUT", "/api/assets/"+itoa(id), map[string]any{"name": "Laptop 1b", "asset_type": "laptop"}), 200)
	want(t, env.Do(t, admin, "GET", "/api/assets/categories", nil), 200)

	// the view-only role reads but cannot change anything
	want(t, env.Do(t, viewer, "GET", "/api/assets", nil), 200)
	want(t, env.Do(t, viewer, "GET", "/api/assets/"+itoa(id), nil), 200)
	want(t, env.Do(t, viewer, "GET", "/api/assets/stats", nil), 200)
	want(t, env.Do(t, viewer, "GET", "/api/assets/categories", nil), 200)
	want(t, env.Do(t, viewer, "POST", "/api/assets", asset), 403)
	want(t, env.Do(t, viewer, "PUT", "/api/assets/"+itoa(id), map[string]any{"name": "x", "asset_type": "laptop"}), 403)
	want(t, env.Do(t, viewer, "POST", "/api/assets/categories", map[string]any{"name": "Cat"}), 403)
	want(t, env.Do(t, viewer, "DELETE", "/api/assets/"+itoa(id), nil), 403)

	// nothing the refused calls tried happened
	if n := env.QueryInt(t, `SELECT count(*) FROM assets`); n != 1 {
		t.Fatalf("assets: %d", n)
	}
	want(t, env.Do(t, admin, "DELETE", "/api/assets/"+itoa(id), nil), 204)
}
