package audit

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		method, route, category, action, resource string
	}{
		{"GET", "/api/employees", CategoryRead, "list", "employees"},
		{"GET", "/api/employees/:id", CategoryRead, "view", "employees"},
		{"GET", "/api/employees/:id/hr-profile", CategoryRead, "view", "employees"},
		{"GET", "/api/candidates/trash", CategoryRead, "list", "candidates/trash"},
		{"GET", "/api/wecom/sync/pending/:id", CategoryRead, "view", "wecom/sync/pending"},
		{"POST", "/api/employees", CategoryWrite, "create", "employees"},
		{"POST", "/api/employees/import", CategoryWrite, "import", "employees"},
		{"POST", "/api/candidates/:id/status", CategoryWrite, "status", "candidates"},
		{"POST", "/api/candidates/trash/restore", CategoryWrite, "restore", "candidates/trash"},
		{"POST", "/api/wecom/sync/pending/:id/approve", CategoryWrite, "approve", "wecom/sync/pending"},
		{"POST", "/api/assets/:id/repair-start", CategoryWrite, "repair_start", "assets"},
		{"POST", "/api/assets/categories", CategoryWrite, "create", "assets/categories"}, // plural noun, not a verb
		{"POST", "/api/employees/:id/departments", CategoryWrite, "create", "employees"},
		{"POST", "/api/candidates/:id/timeline", CategoryWrite, "add_note", "candidates"},
		{"PUT", "/api/employees/:id", CategoryWrite, "update", "employees"},
		{"PATCH", "/api/auth/me/password", CategorySecurity, "update", "auth/me/password"},
		{"DELETE", "/api/employees/:id", CategoryWrite, "delete", "employees"},
		{"DELETE", "/api/candidates/trash", CategoryWrite, "delete", "candidates/trash"},
		// security: who can sign in and what they may do
		{"POST", "/api/users", CategorySecurity, "create", "users"},
		{"PUT", "/api/roles/:id", CategorySecurity, "update", "roles"},
		{"POST", "/api/users/:id/invitation", CategorySecurity, "invite", "users"},
		{"POST", "/api/admin/import", CategorySecurity, "import", "admin"},
		{"DELETE", "/api/auth/passkey/:id", CategorySecurity, "delete", "auth/passkey"},
		{"POST", "/api/auth/me/wecom/bind", CategorySecurity, "bind", "auth/me/wecom"},
		{"GET", "/api/users", CategoryRead, "list", "users"}, // reading the user list is a read
		// export
		{"POST", "/api/reports/export", CategoryExport, "export", "reports"},
		{"GET", "/api/reports/download", CategoryExport, "download", "reports/download"},
		{"GET", "/api/admin/export", CategoryExport, "export", "admin/export"},
		{"GET", "/api/invoices/:id/pdf", CategoryExport, "download", "invoices"},
		{"GET", "/api/audit/export", CategoryExport, "export", "audit"},
		// sign-in
		{"POST", "/api/auth/login/local", CategoryAuth, "login", "auth"},
		{"POST", "/api/auth/logout", CategoryAuth, "logout", "auth"},
		{"POST", "/api/auth/refresh", CategoryAuth, "token_refresh", "auth"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.route, func(t *testing.T) {
			r := Classify(tc.method, tc.route)
			if r.Category != tc.category || r.Action != tc.action || r.Resource != tc.resource {
				t.Fatalf("got %s/%s/%s, want %s/%s/%s", r.Category, r.Action, r.Resource, tc.category, tc.action, tc.resource)
			}
		})
	}
}

func TestClassifyFlags(t *testing.T) {
	if !Classify("GET", "/health").Never || !Classify("GET", "/api/ping").Never {
		t.Fatal("health checks must never be audited")
	}
	for _, route := range []string{"/api/auth/me", "/api/auth/me/menus", "/api/departments/tree", "/api/employees/options", "/api/companies"} {
		if !Classify("GET", route).Skip {
			t.Errorf("GET %s should be skipped as noise", route)
		}
	}
	// the WeCom callback is called by WeCom itself: its changes and failures are recorded, its no-ops are not
	if r := Classify("POST", "/api/wecom/callback"); r.Skip || !r.QuietSuccess || r.Category != CategoryWrite || r.Action != "callback" {
		t.Errorf("POST wecom callback: %+v", r)
	}
	if r := Classify("GET", "/api/wecom/callback"); r.Skip || r.Category != CategoryRead || r.Action != "verify" {
		t.Errorf("GET wecom callback: %+v", r)
	}
	// sensitive reads are never skipped
	for _, route := range []string{"/api/employees/:id", "/api/employees/:id/hr-profile", "/api/reports/employee-allocation", "/api/audit/events"} {
		if Classify("GET", route).Skip {
			t.Errorf("GET %s must not be skipped", route)
		}
	}
	if !Classify("POST", "/api/auth/login/local").Sync || !Classify("POST", "/api/auth/refresh").Async {
		t.Error("login is synchronous and refresh is asynchronous")
	}
	if Classify("POST", "/api/auth/login/local").FailAction != "login_failed" {
		t.Error("a failed login is login_failed")
	}
}

func TestEveryOverrideKeyLooksLikeARoute(t *testing.T) {
	for key := range overrides {
		var method, path string
		for i := range key {
			if key[i] == ' ' {
				method, path = key[:i], key[i+1:]
				break
			}
		}
		if method == "" || path == "" || path[0] != '/' {
			t.Errorf("malformed override key %q", key)
		}
	}
}
