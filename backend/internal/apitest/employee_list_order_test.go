//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Active people come first, then pending, resigned and inactive ones; each group is in name order.
func TestEmployeeListOrdersByStatusThenName(t *testing.T) {
	env := testutil.New(t)
	// A resignation is a status and a date together (migration 000231); the list only reads the status, but the
	// row still has to be one the database allows.
	set := func(name, status string) {
		id := env.Employee(t, name)
		env.Exec(t, `UPDATE employees SET status = $1,
			resign_date = CASE WHEN $1::varchar = 'resigned' THEN business_today() - 30 END WHERE id = $2`, status, id)
	}
	set("a-inactive", "inactive")
	set("b-resigned", "resigned")
	set("c-active", "active")
	set("d-pending", "pending")
	set("e-active", "active")
	set("f-resigned", "resigned")
	set("g-inactive", "inactive")

	got := strings.Join(names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=100", nil))), ",")
	if exp := "c-active,e-active,d-pending,b-resigned,f-resigned,a-inactive,g-inactive"; got != exp {
		t.Fatalf("order = %s, want %s", got, exp)
	}

	// the order holds across pages: page 1 is never followed by a person who belongs before it
	p1 := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=3&page=1", nil)))
	p2 := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=3&page=2", nil)))
	if strings.Join(append(p1, p2...), ",") != "c-active,e-active,d-pending,b-resigned,f-resigned,a-inactive" {
		t.Fatalf("pages = %v %v", p1, p2)
	}
}

// The list carries each person's running projects, with the share on each, and nothing else.
func TestEmployeeListCarriesActiveProjects(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "客户")
	alpha := env.Project(t, client, "Alpha", "P-A")
	beta := env.Project(t, client, "Beta", "")
	gone := env.Project(t, client, "Gone", "P-G")
	over := env.Project(t, client, "Over", "P-O")
	env.Exec(t, `UPDATE projects SET deleted_at = NOW() WHERE id = $1`, gone)

	busy := env.Employee(t, "busy")
	idle := env.Employee(t, "idle")
	env.Assignment(t, busy, alpha, 60, "2024-01-01", "")
	env.Assignment(t, busy, beta, 40, "2024-02-01", "")
	env.Assignment(t, busy, gone, 10, "2024-03-01", "")
	left := env.Assignment(t, busy, over, 50, "2023-01-01", "2023-06-30")
	env.Exec(t, `UPDATE project_assignments SET status = 'left' WHERE id = $1`, left)
	withdrawn := env.Assignment(t, idle, over, 100, "2024-01-01", "")
	env.Exec(t, `UPDATE project_assignments SET deleted_at = NOW() WHERE id = $1`, withdrawn)

	byName := map[string]map[string]any{}
	for _, it := range listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=100", nil)).Items {
		byName[it["name"].(string)] = it
	}

	projects, _ := byName["busy"]["projects"].([]any)
	if len(projects) != 2 {
		t.Fatalf("busy projects = %v, want Alpha and Beta only", byName["busy"]["projects"])
	}
	a, b := projects[0].(map[string]any), projects[1].(map[string]any)
	if a["name"] != "Alpha" || a["code"] != "P-A" || a["allocation_pct"] != float64(60) || a["id"] != float64(alpha) || a["assignment_id"] == nil {
		t.Errorf("first project = %v", a)
	}
	if b["name"] != "Beta" || b["allocation_pct"] != float64(40) {
		t.Errorf("second project = %v", b)
	}
	if _, has := b["code"]; has {
		t.Errorf("a project without a code should not carry one: %v", b)
	}
	if _, has := byName["idle"]["projects"]; has {
		t.Errorf("idle projects = %v, want none", byName["idle"]["projects"])
	}
}
