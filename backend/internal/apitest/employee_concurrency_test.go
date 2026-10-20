//go:build integration

package apitest

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Employee creation under concurrency: creations that generate the employee number (they lock the company row
// first), creations and import rows that bring their own number (the same numbers the generator hands out next),
// company edits and department writes, all at once, several rounds. None may fail with a 500: a deadlock between a
// creation holding the company row and waiting for a number another one has inserted, while that one waits for the
// company row for its foreign key check, was answered as "deadlock detected (SQLSTATE 40P01)".
func TestConcurrentEmployeeCreationsDoNotDeadlock(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	dept := env.Department(t, "并发部门", 0)
	client := env.Client(t, "并发客户")
	project := env.Project(t, client, "并发项目", "CC-1")

	const rounds, perKind = 6, 6
	statuses := map[int]int{}
	var mu sync.Mutex
	record := func(r *testutil.Resp, what string) {
		mu.Lock()
		defer mu.Unlock()
		statuses[r.Status]++
		// an import answers 200 and reports a row that failed on the database as IMPORT_ROW_FAILED
		if r.Status >= 500 || strings.Contains(string(r.Body), "IMPORT_ROW_FAILED") {
			t.Errorf("%s: %s", what, r)
		}
	}
	for round := 0; round < rounds; round++ {
		next := env.QueryInt(t, `SELECT employee_no_next FROM companies WHERE id = $1`, cid)
		var wg sync.WaitGroup
		start := make(chan struct{})
		run := func(what string, f func() *testutil.Resp) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				record(f(), what)
			}()
		}
		for i := 0; i < perKind; i++ {
			i := i
			run("generated number", func() *testutil.Resp {
				return env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{
					"name": fmt.Sprintf("生成%d-%d", round, i), "company_id": cid, "department_ids": []int{dept}, "project_id": project})
			})
			run("own number", func() *testutil.Resp {
				return env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{
					"name": fmt.Sprintf("自带%d-%d", round, i), "company_id": cid, "employee_no": fmt.Sprintf("SS%05d", next+i)})
			})
			run("import row with a number", func() *testutil.Resp {
				return env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{"rows": []map[string]any{
					{"name": fmt.Sprintf("导入%d-%d", round, i), "employee_no": fmt.Sprintf("SS%05d", next+perKind-1-i)}}})
			})
		}
		run("company edit", func() *testutil.Resp {
			return env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(cid), map[string]any{
				"name": "我司", "employee_no_prefix": "SS", "employee_no_width": 5, "employee_no_next": next, "is_wecom_synced": true})
		})
		run("department write", func() *testutil.Resp {
			return env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(dept), map[string]any{"name": fmt.Sprintf("并发部门%d", round)})
		})
		close(start)
		wg.Wait()
	}
	t.Logf("statuses: %v", statuses)
	if n := env.QueryInt(t, `SELECT count(*) - count(DISTINCT employee_no) FROM employees`); n != 0 {
		t.Fatalf("%d duplicate employee numbers", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE name LIKE '生成%'`); n != rounds*perKind {
		t.Fatalf("%d creations with a generated number stored, want %d (they never collide)", n, rounds*perKind)
	}
}
