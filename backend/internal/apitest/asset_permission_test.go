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

func TestAssetImportCreateSkipAndOverwrite(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "BU-Asset", 0)
	mgr := env.Employee(t, "Mgr", dept)
	var mgrNo string
	_ = env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id=$1`, mgr).Scan(&mgrNo)

	// 1. Initial import creates two assets
	r := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"overwrite": false,
		"rows": []any{
			map[string]any{
				"asset_no":            "FA-2026-001",
				"name":                "MacBook Pro 14",
				"asset_type":          "laptop",
				"brand":               "Apple",
				"model":               "M3 Pro",
				"serial_number":       "SN-001",
				"purchase_price":      14999,
				"purchase_date":       "2026-01-15",
				"department_name":     "BU-Asset",
				"manager_employee_no": mgrNo,
			},
			map[string]any{
				"asset_no":   "FA-2026-002",
				"name":       "Dell Monitor",
				"asset_type": "monitor",
			},
		},
	})
	want(t, r, 200)
	res := r.Map(t)
	if int(res["created"].(float64)) != 2 || int(res["errors"].(float64)) != 0 {
		t.Fatalf("expected created=2 errors=0, got %v", res)
	}

	// 2. Import with overwrite=false skips FA-2026-001 and creates FA-2026-003
	r2 := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"overwrite": false,
		"rows": []any{
			map[string]any{"asset_no": "FA-2026-001", "name": "Changed Name", "asset_type": "laptop"},
			map[string]any{"asset_no": "FA-2026-003", "name": "Keychron K2", "asset_type": "peripheral"},
		},
	})
	want(t, r2, 200)
	res2 := r2.Map(t)
	if int(res2["created"].(float64)) != 1 || int(res2["skipped"].(float64)) != 1 {
		t.Fatalf("expected created=1 skipped=1, got %v", res2)
	}

	// 3. Import with overwrite=true updates FA-2026-001
	r3 := env.Do(t, testutil.Admin, "POST", "/api/assets/import", map[string]any{
		"overwrite": true,
		"rows": []any{
			map[string]any{"asset_no": "FA-2026-001", "name": "MacBook Pro 16", "asset_type": "laptop"},
		},
	})
	want(t, r3, 200)
	res3 := r3.Map(t)
	if int(res3["updated"].(float64)) != 1 {
		t.Fatalf("expected updated=1, got %v", res3)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE asset_no='FA-2026-001' AND name='MacBook Pro 16' AND department_id=$1 AND manager_id=$2`, dept, mgr); n != 1 {
		t.Fatalf("expected FA-2026-001 updated with kept dept/manager, got %d", n)
	}
}
