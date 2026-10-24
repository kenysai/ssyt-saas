//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type certBatch struct {
	ClientCertifications []struct {
		EmployeeID int    `json:"employee_id"`
		Level      string `json:"level"`
		Client     struct {
			Name string `json:"name"`
		} `json:"client"`
	} `json:"client_certifications"`
	ProjectCertifications []struct {
		EmployeeID int    `json:"employee_id"`
		Level      string `json:"level"`
		Project    struct {
			Name string `json:"name"`
		} `json:"project"`
	} `json:"project_certifications"`
}

func TestCertificationsOfSeveralEmployeesInOneRequest(t *testing.T) {
	env := testutil.New(t)
	a, b, other := env.Employee(t, "a"), env.Employee(t, "b"), env.Employee(t, "other")
	client := env.Client(t, "Client X")
	project := env.Project(t, client, "Project Y", "PY")
	for _, e := range []int{a, b, other} {
		env.Exec(t, `INSERT INTO employee_client_certifications (employee_id, client_id, level, certified_at) VALUES ($1,$2,'L2','2026-01-01')`, e, client)
		env.Exec(t, `INSERT INTO employee_project_certifications (employee_id, project_id, level, certified_at) VALUES ($1,$2,'L3','2026-02-01')`, e, project)
	}
	// a certification that was taken back does not count
	env.Exec(t, `INSERT INTO employee_client_certifications (employee_id, client_id, level, certified_at, deleted_at) VALUES ($1,$2,'L1','2025-01-01', now())`, a, client)

	r := env.Do(t, testutil.Admin, "GET", "/api/allocations/certifications/employees?ids="+itoa(a)+","+itoa(b), nil)
	want(t, r, 200)
	var got certBatch
	r.Decode(t, &got)
	if len(got.ClientCertifications) != 2 || len(got.ProjectCertifications) != 2 {
		t.Fatalf("the certifications of the two employees only, none taken back: %s", r.Body)
	}
	for _, c := range got.ClientCertifications {
		if c.EmployeeID == other || c.Level != "L2" || c.Client.Name != "Client X" {
			t.Fatalf("client certification: %+v", c)
		}
	}
	for _, c := range got.ProjectCertifications {
		if c.EmployeeID == other || c.Project.Name != "Project Y" {
			t.Fatalf("project certification: %+v", c)
		}
	}

	// what the one-employee answer says about an employee is what the batch says about them
	one := env.Do(t, testutil.Admin, "GET", "/api/allocations/certifications/employee/"+itoa(a), nil)
	want(t, one, 200)
	var single certBatch
	one.Decode(t, &single)
	if len(single.ClientCertifications) != 1 || len(single.ProjectCertifications) != 1 {
		t.Fatalf("the answer for one employee changed: %s", one.Body)
	}
}

func TestCertificationsOfSeveralEmployeesAnswersAnEmptyListWithNobody(t *testing.T) {
	env := testutil.New(t)
	r := env.Do(t, testutil.Admin, "GET", "/api/allocations/certifications/employees", nil)
	want(t, r, 200)
	var got certBatch
	r.Decode(t, &got)
	if got.ClientCertifications == nil || got.ProjectCertifications == nil || len(got.ClientCertifications)+len(got.ProjectCertifications) != 0 {
		t.Fatalf("no employees: empty lists, not null: %s", r.Body)
	}
}

func TestCertificationsOfSeveralEmployeesRefusesWhatIsNotAListOfIds(t *testing.T) {
	env := testutil.New(t)
	for _, ids := range []string{"1,x", "1,,2", "-3", "99999999999", "0"} {
		want(t, env.Do(t, testutil.Admin, "GET", "/api/allocations/certifications/employees?ids="+ids, nil), 400)
	}
	tooMany := ""
	for i := 1; i <= 1001; i++ {
		if i > 1 {
			tooMany += ","
		}
		tooMany += itoa(i)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/allocations/certifications/employees?ids="+tooMany, nil), 400)
}

func TestCertificationsOfSeveralEmployeesNeedTheAllocationViewRight(t *testing.T) {
	env := testutil.New(t)
	e := env.Employee(t, "a")
	path := "/api/allocations/certifications/employees?ids=" + itoa(e)
	want(t, env.Do(t, testutil.Anonymous, "GET", path, nil), 401)
	want(t, env.Do(t, testutil.User("t-none"), "GET", path, nil), 403)
	want(t, env.Do(t, testutil.User("t-full"), "GET", path, nil), 200)
}
