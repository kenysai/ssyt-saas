//go:build integration

package apitest

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/testutil"
)

// wxFixture: a local department tree that was built by hand, WeCom departments as a sync staged them (with other
// ids and a different structure), and employees known to WeCom by their main department.
type wxFixture struct {
	env                   *testutil.Env
	localBU2, localWallet int
	record                int
}

func newWxFixture(t *testing.T) *wxFixture {
	env := testutil.New(t)
	f := &wxFixture{env: env}
	f.localBU2 = env.Department(t, "BU2", 0)
	f.localWallet = env.Department(t, "Team-Wallet", f.localBU2)
	f.record = env.QueryInt(t, `INSERT INTO wecom_sync_records (sync_type, status) VALUES ('departments','completed') RETURNING id`)
	// WeCom: 1 公司 > 2 BU2 > 55 Team-Wallet ; 60 Team-Ops (no local counterpart)
	f.stageDept(t, 1, "公司", 0)
	f.stageDept(t, 2, "BU2", 1)
	f.stageDept(t, 55, "Team-Wallet", 2)
	f.stageDept(t, 60, "Team-Ops", 2)
	return f
}

func (f *wxFixture) stageDept(t *testing.T, id int, name string, parent int) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"id": id, "name": name, "parentid": parent})
	f.env.Exec(t, `INSERT INTO wecom_sync_pending_changes (sync_record_id, entity_type, wecom_id, change_type, proposed_data, status)
		VALUES ($1,'department',$2,'create',$3,'rejected')`, f.record, fmt.Sprint(id), raw)
}

// employee known to WeCom: main department and department list as a sync staged them
func (f *wxFixture) wxEmployee(t *testing.T, name, userID string, main int, depts ...int) int {
	t.Helper()
	id := f.env.Employee(t, name)
	f.env.Exec(t, `UPDATE employees SET wecom_userid=$2, main_department_id=$3 WHERE id=$1`, id, userID, main)
	raw, _ := json.Marshal(map[string]any{"UserId": userID, "name": name, "department": depts, "main_department": main})
	f.env.Exec(t, `INSERT INTO wecom_sync_pending_changes (sync_record_id, entity_type, wecom_id, change_type, proposed_data, status)
		VALUES ($1,'employee',$2,'conflict',$3,'approved')`, f.record, userID, raw)
	return id
}

func (f *wxFixture) departmentsOf(t *testing.T, employeeID int) []int {
	t.Helper()
	rows, err := f.env.Pool.Query(context.Background(),
		`SELECT department_id FROM employee_departments WHERE employee_id=$1 ORDER BY is_primary DESC, department_id`, employeeID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

type mapItem struct {
	WxDeptID      int               `json:"wx_dept_id"`
	Name          string            `json:"name"`
	Path          string            `json:"path"`
	EmployeeCount int               `json:"employee_count"`
	Mapped        *struct{ ID int } `json:"mapped"`
	Suggestion    *struct {
		Department struct{ ID int } `json:"department"`
		Reason     string           `json:"reason"`
	} `json:"suggestion"`
}

func (f *wxFixture) items(t *testing.T) map[int]mapItem {
	t.Helper()
	r := f.env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/department-map", nil)
	want(t, r, 200)
	var view struct {
		Items       []mapItem `json:"items"`
		Departments []struct {
			ID   int    `json:"id"`
			Path string `json:"path"`
		} `json:"departments"`
	}
	r.Decode(t, &view)
	if len(view.Departments) != 2 {
		t.Fatalf("local departments offered: %v", view.Departments)
	}
	out := map[int]mapItem{}
	for _, it := range view.Items {
		out[it.WxDeptID] = it
	}
	return out
}

func (f *wxFixture) save(t *testing.T, changes ...map[string]any) *testutil.Resp {
	return f.env.Do(t, testutil.Admin, "PUT", "/api/wecom/sync/department-map", map[string]any{"changes": changes})
}

func TestDepartmentMapIsForWhoMayManageDepartments(t *testing.T) {
	f := newWxFixture(t)
	env := f.env
	empSync := env.CreateUser(t, "u-empsync", 0, "t_sync_emp")    // wecom:sync-employees only (like hr)
	deptSync := env.CreateUser(t, "u-deptsync", 0, "t_sync_dept") // wecom:sync-departments
	for _, call := range [][2]string{
		{"GET", "/api/wecom/sync/department-map"}, {"PUT", "/api/wecom/sync/department-map"},
		{"GET", "/api/wecom/sync/department-map/employees"}, {"POST", "/api/wecom/sync/department-map/employees"},
	} {
		body := map[string]any{"changes": []any{}}
		want(t, env.Do(t, testutil.Anonymous, call[0], call[1], body), 401)
		want(t, env.Do(t, testutil.User("t-none"), call[0], call[1], body), 403)
		want(t, env.Do(t, empSync, call[0], call[1], body), 403) // it decides who is in which department
		want(t, env.Do(t, deptSync, call[0], call[1], body), 200)
		want(t, env.Do(t, testutil.Admin, call[0], call[1], body), 200)
	}
}

func TestDepartmentMapListsWeComDepartmentsWithSuggestions(t *testing.T) {
	f := newWxFixture(t)
	f.wxEmployee(t, "a", "a", 55, 55)
	f.wxEmployee(t, "b", "b", 55, 55)
	f.wxEmployee(t, "c", "c", 60, 60)
	items := f.items(t)
	if len(items) != 4 {
		t.Fatalf("WeCom departments: %v", items)
	}
	if it := items[55]; it.Path != "公司 / BU2 / Team-Wallet" || it.EmployeeCount != 2 || it.Mapped != nil ||
		it.Suggestion == nil || it.Suggestion.Department.ID != f.localWallet || it.Suggestion.Reason != "same_name_and_parent" {
		t.Fatalf("55: %+v", it)
	}
	// the root name differs between the trees, but BU2 is the only one of that name
	if it := items[2]; it.Suggestion == nil || it.Suggestion.Department.ID != f.localBU2 || it.Suggestion.Reason != "same_name" {
		t.Fatalf("2: %+v", it)
	}
	if it := items[60]; it.EmployeeCount != 1 || it.Suggestion != nil { // no local department of that name: no guess
		t.Fatalf("60: %+v", it)
	}
}

func TestDepartmentMapSaveValidatesAndRemoves(t *testing.T) {
	f := newWxFixture(t)
	want(t, f.save(t, map[string]any{"wx_dept_id": 55, "department_id": 99999}), 400)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM wecom_department_map`); n != 0 {
		t.Fatalf("a refused save must store nothing, found %d", n)
	}
	// several WeCom departments may stand for one local department
	want(t, f.save(t, map[string]any{"wx_dept_id": 55, "department_id": f.localWallet}, map[string]any{"wx_dept_id": 60, "department_id": f.localWallet}), 200)
	items := f.items(t)
	if items[55].Mapped == nil || items[55].Mapped.ID != f.localWallet || items[60].Mapped == nil || items[60].Mapped.ID != f.localWallet {
		t.Fatalf("after save: %+v %+v", items[55], items[60])
	}
	if items[55].Suggestion != nil {
		t.Fatal("a department that is mapped carries no suggestion")
	}
	// the change is by id, replacing; null removes
	want(t, f.save(t, map[string]any{"wx_dept_id": 55, "department_id": f.localBU2}, map[string]any{"wx_dept_id": 60, "department_id": nil}), 200)
	items = f.items(t)
	if items[55].Mapped.ID != f.localBU2 || items[60].Mapped != nil {
		t.Fatalf("after replace/remove: %+v %+v", items[55], items[60])
	}
}

func TestFillGivesDepartmentsOnlyToThoseWithoutAndLeavesTheRest(t *testing.T) {
	f := newWxFixture(t)
	env := f.env
	a := f.wxEmployee(t, "needs-department", "a", 55, 55, 2)
	b := f.wxEmployee(t, "unmapped-only", "b", 60, 60)
	c := f.wxEmployee(t, "has-departments", "c", 55, 55)
	env.Exec(t, `INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES ($1,$2,TRUE)`, c, f.localBU2) // set by hand
	d := env.Employee(t, "unknown-to-wecom")
	want(t, f.save(t, map[string]any{"wx_dept_id": 55, "department_id": f.localWallet}, map[string]any{"wx_dept_id": 2, "department_id": f.localBU2}), 200)

	// preview writes nothing and says what would happen
	r := env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/department-map/employees", nil)
	want(t, r, 200)
	raw := r.Map(t)
	if int(raw["filled"].(float64)) != 1 || int(raw["unmapped"].(float64)) != 1 || int(raw["unknown"].(float64)) != 1 || int(raw["already_have"].(float64)) != 1 {
		t.Fatalf("preview: %v", raw)
	}
	if len(f.departmentsOf(t, a)) != 0 {
		t.Fatal("a preview must write nothing")
	}

	// apply: a gets both, WeCom's main department primary; the rest is untouched
	r = env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/department-map/employees", nil)
	want(t, r, 200)
	if got := f.departmentsOf(t, a); len(got) != 2 || got[0] != f.localWallet || got[1] != f.localBU2 {
		t.Fatalf("a: %v, want [%d %d] with the main department first", got, f.localWallet, f.localBU2)
	}
	if got := f.departmentsOf(t, c); len(got) != 1 || got[0] != f.localBU2 {
		t.Fatalf("someone who already had departments must be left alone: %v", got)
	}
	if len(f.departmentsOf(t, b)) != 0 || len(f.departmentsOf(t, d)) != 0 {
		t.Fatal("unmapped and unknown employees get nothing")
	}
	// applying again changes nothing
	r = env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/department-map/employees", nil)
	want(t, r, 200)
	if got := int(r.Map(t)["filled"].(float64)); got != 0 {
		t.Fatalf("a second apply filled %d", got)
	}
}

// Approving an employee change used to wipe the employee's departments when none of their WeCom departments was
// linked to a local one (which is every department here): it deleted first and inserted what it could resolve.
func TestSyncingAnEmployeeNeverErasesDepartmentsItCannotReplace(t *testing.T) {
	f := newWxFixture(t)
	env := f.env
	emp := f.wxEmployee(t, "e", "e", 55, 55)
	env.Exec(t, `INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES ($1,$2,TRUE)`, emp, f.localBU2)
	svc := wecom.NewOrgSyncService(nil, env.Pool)
	sync := func(depts []int, main int) {
		t.Helper()
		tx, err := env.Pool.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background())
		if err := svc.SyncEmployeeDepartments(context.Background(), tx, emp, depts, main); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	sync([]int{55}, 55) // 55 is not mapped yet: what the employee has stays
	if got := f.departmentsOf(t, emp); len(got) != 1 || got[0] != f.localBU2 {
		t.Fatalf("an unmapped WeCom department erased the departments: %v", got)
	}
	want(t, f.save(t, map[string]any{"wx_dept_id": 55, "department_id": f.localWallet}), 200)
	sync([]int{55}, 55) // now it is mapped: the employee's departments follow WeCom
	if got := f.departmentsOf(t, emp); len(got) != 1 || got[0] != f.localWallet {
		t.Fatalf("a mapped WeCom department should set the departments: %v", got)
	}
}

// The count next to a WeCom department is the people employed today: a former colleague who was in it does not
// count, the mapping decides where the people who are here get put.
func TestDepartmentMapCountsToday(t *testing.T) {
	f := newWxFixture(t)
	f.wxEmployee(t, "here", "here", 55, 55)
	left := f.wxEmployee(t, "left", "left", 55, 55)
	f.env.Exec(t, `UPDATE employees SET status = 'resigned', resign_date = business_today() - 30 WHERE id = $1`, left)
	if it := f.items(t)[55]; it.EmployeeCount != 1 {
		t.Fatalf("employee_count = %d, want 1 (the person employed today)", it.EmployeeCount)
	}
}
