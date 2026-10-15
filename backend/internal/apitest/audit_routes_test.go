//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/testutil"
)

// routesOnlyWhenConfigured exist in production but not in the test environment (WeCom callback token unset).
var routesOnlyWhenConfigured = map[string]bool{
	"GET /api/wecom/callback":  true,
	"POST /api/wecom/callback": true,
}

// Every real route gets a rule with a resource, an action and a category, so a new route is audited
// without anyone registering it.
func TestAuditEveryRouteIsClassified(t *testing.T) {
	env := testutil.New(t)
	routes := env.Engine.Routes()
	if len(routes) < 100 {
		t.Fatalf("suspiciously few routes: %d", len(routes))
	}
	for _, r := range routes {
		rule := audit.Classify(r.Method, r.Path)
		if rule.Never {
			continue
		}
		if rule.Action == "" || rule.Category == "" || (rule.Resource == "" && rule.Category != audit.CategoryAuth) {
			t.Errorf("%s %s has no complete audit rule: %+v", r.Method, r.Path, rule)
		}
		if len(rule.Action) > 50 || len(rule.Resource) > 100 {
			t.Errorf("%s %s: rule does not fit the columns: %+v", r.Method, r.Path, rule)
		}
		if len(r.Path) > 200 {
			t.Errorf("%s %s: route longer than the route column", r.Method, r.Path)
		}
		switch r.Method {
		case "GET":
			if rule.Category != audit.CategoryRead && rule.Category != audit.CategoryExport {
				t.Errorf("GET %s should be a read or an export, got %s", r.Path, rule.Category)
			}
		case "POST", "PUT", "PATCH", "DELETE":
			if rule.Category == audit.CategoryRead {
				t.Errorf("%s %s changes data but is classified as a read", r.Method, r.Path)
			}
		}
	}
}

// A listed override or skip for a route that no longer exists is stale: it would silently stop doing its job
// for the route that replaced it.
func TestAuditOverridesPointAtRealRoutes(t *testing.T) {
	env := testutil.New(t)
	real := map[string]bool{}
	for _, r := range env.Engine.Routes() {
		real[r.Method+" "+r.Path] = true
	}
	for _, key := range audit.OverrideKeys() {
		if !real[key] && !routesOnlyWhenConfigured[key] {
			t.Errorf("audit override %q matches no route", key)
		}
	}
}

// The reference-data reads that are skipped as noise are exactly the GETs listed; every other GET stays audited,
// in particular everything that shows a person or a report.
func TestAuditSensitiveReadsAreNeverSkipped(t *testing.T) {
	env := testutil.New(t)
	for _, r := range env.Engine.Routes() {
		if r.Method != "GET" {
			continue
		}
		rule := audit.Classify(r.Method, r.Path)
		if !rule.Skip {
			continue
		}
		for _, sensitive := range []string{":id", "hr-profile", "/reports/", "/audit/", "export", "download"} {
			if strings.Contains(r.Path, sensitive) && !strings.HasPrefix(r.Path, "/api/auth/activate/:token") {
				t.Errorf("GET %s is skipped but looks sensitive (%s)", r.Path, sensitive)
			}
		}
	}
}
