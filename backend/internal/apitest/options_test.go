//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func optionList(t *testing.T, r *testutil.Resp) []map[string]any {
	t.Helper()
	want(t, r, 200)
	var out []map[string]any
	r.Decode(t, &out)
	return out
}

func optionNames(opts []map[string]any) []string {
	out := []string{}
	for _, o := range opts {
		out = append(out, o["name"].(string))
	}
	return out
}

// A page that only lets someone pick a person or a project must not need the right to read every
// record: the pickers are open to whoever has a page that needs them, and show only what a picker needs.
func TestPickersAreOpenToThePagesThatNeedThem(t *testing.T) {
	env := testutil.New(t)
	env.Employee(t, "Alice")
	client := env.Client(t, "C")
	env.Project(t, client, "Proj", "P-1")
	roles := map[string]testutil.Identity{
		"project_manager": env.CreateUser(t, "u-pm", 0, "project_manager"), // project:view, allocation:*, no employee:view
		"employee":        env.CreateUser(t, "u-emp", 0, "employee"),       // allocation:view only
		"administration":  env.CreateUser(t, "u-adm", 0, "administration"), // asset:*
		"hr":              env.CreateUser(t, "u-hr", 0, "hr"),              // employee:*, hr:*, no project:view
	}
	finance := env.CreateUser(t, "u-fin", 0, "finance") // project:view (000207) + invoices

	for name, who := range roles {
		if got := optionNames(optionList(t, env.Do(t, who, "GET", "/api/employees/options", nil))); len(got) != 1 || got[0] != "Alice" {
			t.Errorf("%s: employee options %v", name, got)
		}
	}
	for _, name := range []string{"project_manager", "employee", "hr"} {
		if got := optionNames(optionList(t, env.Do(t, roles[name], "GET", "/api/projects/options", nil))); len(got) != 1 || got[0] != "Proj" {
			t.Errorf("%s: project options %v", name, got)
		}
	}
	// finance reads projects, and a project page picks its members, so both pickers open for it
	if got := optionNames(optionList(t, env.Do(t, finance, "GET", "/api/projects/options", nil))); len(got) != 1 || got[0] != "Proj" {
		t.Errorf("finance: project options %v", got)
	}
	if got := optionNames(optionList(t, env.Do(t, finance, "GET", "/api/employees/options", nil))); len(got) != 1 || got[0] != "Alice" {
		t.Errorf("finance: employee options %v", got)
	}
	// nobody else
	for _, path := range []string{"/api/employees/options", "/api/projects/options"} {
		want(t, env.Do(t, testutil.Anonymous, "GET", path, nil), 401)
		want(t, env.Do(t, testutil.User("t-none"), "GET", path, nil), 403)
	}
	want(t, env.Do(t, roles["administration"], "GET", "/api/projects/options", nil), 403)

	// and the records themselves stay closed to those who only pick: a project manager cannot read the employee list
	want(t, env.Do(t, roles["project_manager"], "GET", "/api/employees", nil), 403)
	want(t, env.Do(t, roles["employee"], "GET", "/api/projects", nil), 403)
}

func TestEmployeeOptionsContentFilterAndScope(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	env.Employee(t, "e-root", root)
	me := env.Employee(t, "me-child", child, root)
	env.Employee(t, "alpha")
	gone := env.Employee(t, "gone")
	env.Exec(t, `UPDATE employees SET status='resigned', resign_date = business_today() - 30 WHERE id=$1`, gone)

	// only what a picker needs, active people by default
	all := optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options", nil))
	if len(all) != 3 {
		t.Fatalf("active people: %v", optionNames(all))
	}
	for _, o := range all {
		for _, secret := range []string{"email", "phone", "birth_date", "identity_number", "address", "salary"} {
			if _, has := o[secret]; has {
				t.Errorf("an option must not carry %q: %v", secret, o)
			}
		}
		if _, ok := o["department_ids"].([]any); !ok || o["employee_no"] == "" {
			t.Errorf("option shape: %v", o)
		}
	}
	// the departments are there for the pages that filter by them, primary first
	for _, o := range all {
		if o["name"] == "me-child" {
			ids := o["department_ids"].([]any)
			if len(ids) != 2 || int(ids[0].(float64)) != child {
				t.Fatalf("departments of me-child: %v (want %d first)", ids, child)
			}
		}
	}
	// a picker tells two people of the same name apart by job title and department
	env.Exec(t, `UPDATE employees SET position='Developer' WHERE name='alpha'`)
	var childName string
	if err := env.Pool.QueryRow(t.Context(), `SELECT name FROM departments WHERE id=$1`, child).Scan(&childName); err != nil {
		t.Fatal(err)
	}
	for _, o := range optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options", nil)) {
		switch o["name"] {
		case "alpha":
			if o["position"] != "Developer" {
				t.Errorf("alpha position: %v", o["position"])
			}
		case "me-child":
			if o["department_name"] != childName {
				t.Errorf("me-child department_name = %v, want %s", o["department_name"], childName)
			}
		}
	}
	// status overrides ("" or "all" includes every status), name searches, limit bounds
	if got := optionNames(optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options?status=resigned", nil))); len(got) != 1 || got[0] != "gone" {
		t.Fatalf("status=resigned: %v", got)
	}
	for _, st := range []string{"", "all"} {
		if got := optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options?status="+st, nil)); len(got) != len(all)+1 {
			t.Fatalf("status=%q should return active + resigned (%d), got %d", st, len(all)+1, len(got))
		}
	}
	if got := optionNames(optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options?name=ALPH", nil))); len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("name search: %v", got)
	}
	if got := optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options?limit=2", nil)); len(got) != 2 {
		t.Fatalf("limit=2 gave %d", len(got))
	}

	// a department-scoped user is offered only the people of their scope, the same as in the list
	scoped := env.CreateUser(t, "t-dept", me, "t_dept")
	got := optionNames(optionList(t, env.Do(t, scoped, "GET", "/api/employees/options", nil)))
	for _, n := range got {
		if n == "alpha" {
			t.Fatalf("the picker leaked someone outside the scope: %v", got)
		}
	}
	if len(got) == 0 {
		t.Fatal("the scoped user should see their own department")
	}
	empty := env.CreateUser(t, "t-dept-empty", 0, "t_dept")
	if got := optionList(t, env.Do(t, empty, "GET", "/api/employees/options", nil)); len(got) != 0 {
		t.Fatalf("a user with no departments must be offered nobody: %v", got)
	}
}

func TestProjectOptionsFilterAndShape(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	env.Exec(t, `UPDATE clients SET short_name='Cee' WHERE id=$1`, client)
	env.Project(t, client, "Alpha", "A-1")
	pending := env.Project(t, client, "Beta", "")
	env.Exec(t, `UPDATE projects SET status='pending' WHERE id=$1`, pending)

	all := optionList(t, env.Do(t, testutil.Admin, "GET", "/api/projects/options", nil))
	if len(all) != 2 {
		t.Fatalf("projects: %v", optionNames(all))
	}
	for _, o := range all {
		for _, extra := range []string{"contract_amount", "billing_type", "notes", "description", "client_owner_phone"} {
			if _, has := o[extra]; has {
				t.Errorf("an option must not carry %q: %v", extra, o)
			}
		}
	}
	for _, o := range all {
		if o["client_name"] != "C" || o["client_id"] == nil {
			t.Errorf("a project option carries its client: %v", o)
		}
		// the picker names the client the way the lists do, by its short name
		if o["client_short_name"] != "Cee" {
			t.Errorf("a project option carries its client's short name: %v", o)
		}
	}
	if got := optionNames(optionList(t, env.Do(t, testutil.Admin, "GET", "/api/projects/options?status=active", nil))); len(got) != 1 || got[0] != "Alpha" {
		t.Fatalf("status=active: %v", got)
	}
	if got := optionNames(optionList(t, env.Do(t, testutil.Admin, "GET", "/api/projects/options?name=bet", nil))); len(got) != 1 || got[0] != "Beta" {
		t.Fatalf("name search: %v", got)
	}
}
