//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// One representative route per module family: anonymous -> 401, authenticated
// without the permission -> 403, with the permission (t-full) -> 2xx.
func TestPermissionGating(t *testing.T) {
	env := testutil.New(t)
	cases := []struct {
		name, method, path string
		body               any
		okStatus           int
	}{
		{"employees", "GET", "/api/employees", nil, 200},
		{"projects", "GET", "/api/projects", nil, 200},
		{"allocation", "GET", "/api/allocations/assignments", nil, 200},
		{"recruitment", "GET", "/api/jobs", nil, 200},
		{"config write", "POST", "/api/position-configs", map[string]any{"name": "test-gate-position"}, 201},
		{"company write", "POST", "/api/companies", map[string]any{"name": "Gate Co", "employee_no_prefix": "G", "employee_no_width": 4, "employee_no_next": 1}, 201},
		{"wecom sync", "GET", "/api/wecom/sync/records", nil, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Anonymous, c.method, c.path, c.body), 401)
			want(t, env.Do(t, testutil.User("t-none"), c.method, c.path, c.body), 403)
			want(t, env.Do(t, testutil.User("t-full"), c.method, c.path, c.body), c.okStatus)
			if c.method == "GET" {
				want(t, env.Do(t, testutil.Admin, c.method, c.path, c.body), c.okStatus)
			}
		})
	}
}

func TestInvalidTokenRejected(t *testing.T) {
	env := testutil.New(t)
	r := env.DoRaw(t, testutil.Anonymous, "GET", "/api/employees", "application/json", nil)
	want(t, r, 401)
}

// Admin-only route group must reject a non-admin even with full business permissions.
func TestAdminRoutesRequireAdminRole(t *testing.T) {
	env := testutil.New(t)
	want(t, env.Do(t, testutil.User("t-full"), "GET", "/api/admin/export", nil), 403)
}
