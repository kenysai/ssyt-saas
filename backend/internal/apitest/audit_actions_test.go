//go:build integration

package apitest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/testutil"
)

// routeActionsFile is the list of every action the classifier derives from the real routes. The frontend's locale
// test reads it and requires a wording for each in both languages, so a route whose action has no wording fails
// there instead of showing a raw value such as "reorder" in the audit log.
func routeActionsFile() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "frontend", "src", "modules", "audit", "route-actions.json")
}

// The list is generated from the classifier and the router here, never written by hand: when it is out of date
// this test fails; AUDIT_UPDATE_ROUTE_ACTIONS=1 rewrites it.
func TestAuditRouteActionsListIsCurrent(t *testing.T) {
	env := testutil.New(t)
	set := map[string]bool{}
	for _, r := range env.Engine.Routes() {
		rule := audit.Classify(r.Method, r.Path)
		if rule.Never {
			continue
		}
		set[rule.Action] = true
		if rule.FailAction != "" {
			set[rule.FailAction] = true
		}
	}
	actions := make([]string, 0, len(set))
	for a := range set {
		actions = append(actions, a)
	}
	sort.Strings(actions)
	want, err := json.MarshalIndent(actions, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')

	path := routeActionsFile()
	if os.Getenv("AUDIT_UPDATE_ROUTE_ACTIONS") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (AUDIT_UPDATE_ROUTE_ACTIONS=1 writes it)", path, err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s is out of date with the routes; run this test with AUDIT_UPDATE_ROUTE_ACTIONS=1 and add a wording for each new action.\nwant:\n%s", path, want)
	}
}
