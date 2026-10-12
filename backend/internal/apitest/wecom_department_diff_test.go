//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type diffFixture struct {
	*wxFixture
	p, w, o, d, a, b int
}

// Local: Platform > Wallet ; Ops ; 数据 ; A > B. WeCom (all mapped): 公司 > 平台部 > 钱包组 > 运营 ; 公司 > 数据 ;
// A under B (which here is A's own sub-department), B at the top.
func newDiffFixture(t *testing.T) *diffFixture {
	env := testutil.New(t)
	f := &diffFixture{wxFixture: &wxFixture{env: env}}
	f.record = env.QueryInt(t, `INSERT INTO wecom_sync_records (sync_type, status) VALUES ('departments','completed') RETURNING id`)
	f.p = env.Department(t, "Platform", 0)
	f.w = env.Department(t, "Wallet", f.p)
	f.o = env.Department(t, "Ops", 0)
	f.d = env.Department(t, "数据", 0)
	f.a = env.Department(t, "A", 0)
	f.b = env.Department(t, "B", f.a)
	for _, wx := range []struct {
		id     int
		name   string
		parent int
	}{{1, "公司", 0}, {10, "平台部", 1}, {11, "钱包组", 10}, {12, "运营", 11}, {13, "数据", 1}, {20, "A", 21}, {21, "B", 0}} {
		f.stageDept(t, wx.id, wx.name, wx.parent)
	}
	for wx, local := range map[int]int{10: f.p, 11: f.w, 12: f.o, 13: f.d, 20: f.a, 21: f.b} {
		env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES ($1,$2,'test')`, wx, local)
	}
	return f
}

type diffView struct {
	Items []struct {
		DepartmentID   int    `json:"department_id"`
		NameDiffers    bool   `json:"name_differs"`
		WxName         string `json:"wx_name"`
		ParentStatus   string `json:"parent_status"`
		WantedParentID *int   `json:"wanted_parent_id"`
	} `json:"items"`
	Compared  int `json:"compared"`
	Ambiguous int `json:"ambiguous"`
}

func (f *diffFixture) diff(t *testing.T) map[int]struct {
	NameDiffers bool
	WxName      string
	Parent      string
	Wanted      *int
} {
	t.Helper()
	r := f.env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/department-diff", nil)
	want(t, r, 200)
	var v diffView
	r.Decode(t, &v)
	out := map[int]struct {
		NameDiffers bool
		WxName      string
		Parent      string
		Wanted      *int
	}{}
	for _, it := range v.Items {
		out[it.DepartmentID] = struct {
			NameDiffers bool
			WxName      string
			Parent      string
			Wanted      *int
		}{it.NameDiffers, it.WxName, it.ParentStatus, it.WantedParentID}
	}
	return out
}

func (f *diffFixture) apply(t *testing.T, names, moves []int) (renamed, moved int, failed []map[string]any) {
	t.Helper()
	r := f.env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/department-diff", map[string]any{"names": names, "moves": moves})
	want(t, r, 200)
	m := r.Map(t)
	for _, x := range m["failed"].([]any) {
		failed = append(failed, x.(map[string]any))
	}
	return int(m["renamed"].(float64)), int(m["moved"].(float64)), failed
}

func (f *diffFixture) name(t *testing.T, id int) string {
	var n string
	if err := f.env.Pool.QueryRow(t.Context(), `SELECT name FROM departments WHERE id=$1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *diffFixture) parent(t *testing.T, id int) int {
	return f.env.QueryInt(t, `SELECT COALESCE(parent_id, 0) FROM departments WHERE id=$1`, id)
}

func TestDepartmentDiffListsNameAndPlaceDifferences(t *testing.T) {
	f := newDiffFixture(t)
	got := f.diff(t)

	if it := got[f.p]; !it.NameDiffers || it.WxName != "平台部" || it.Parent != "unknown" {
		t.Fatalf("Platform: %+v", it) // its WeCom parent (the company) is not mapped
	}
	if it := got[f.w]; !it.NameDiffers || it.Parent != "same" {
		t.Fatalf("Wallet: %+v", it)
	}
	if it := got[f.o]; !it.NameDiffers || it.Parent != "differs" || it.Wanted == nil || *it.Wanted != f.w {
		t.Fatalf("Ops: %+v", it) // WeCom has it under Wallet
	}
	if _, listed := got[f.d]; listed {
		t.Fatalf("数据 has the same name and no place to compare: %+v", got[f.d])
	}
	if it := got[f.a]; it.Parent != "cycle" {
		t.Fatalf("A: %+v", it)
	}
	if it := got[f.b]; it.NameDiffers || it.Parent != "differs" || it.Wanted != nil {
		t.Fatalf("B: %+v", it) // top level in WeCom, under A here
	}
}

func TestDepartmentDiffNeedsTheDepartmentSyncPermission(t *testing.T) {
	f := newDiffFixture(t)
	want(t, f.env.Do(t, testutil.Anonymous, "GET", "/api/wecom/sync/department-diff", nil), 401)
	want(t, f.env.Do(t, testutil.User("t-none"), "GET", "/api/wecom/sync/department-diff", nil), 403)
	body := map[string]any{"names": []int{f.p}, "moves": []int{}}
	want(t, f.env.Do(t, testutil.Anonymous, "POST", "/api/wecom/sync/department-diff", body), 401)
	want(t, f.env.Do(t, testutil.User("t-none"), "POST", "/api/wecom/sync/department-diff", body), 403)
	if f.name(t, f.p) != "Platform" {
		t.Fatal("a refused request renamed a department")
	}

	// someone who may sync employees but not departments is refused too: this decides how the organisation is shaped
	f.env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_sync_emp','t_sync_emp','',false,'all')
		ON CONFLICT (code) DO NOTHING`)
	f.env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code='t_sync_emp')`)
	f.env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code='t_sync_emp' AND p.code='wecom:sync-employees'`)
	employeesOnly := f.env.CreateUser(t, "u-sync-emp", 0, "t_sync_emp")
	want(t, f.env.Do(t, employeesOnly, "GET", "/api/wecom/sync/department-diff", nil), 403)
	want(t, f.env.Do(t, employeesOnly, "POST", "/api/wecom/sync/department-diff", body), 403)
	if f.name(t, f.p) != "Platform" {
		t.Fatal("a refused request renamed a department")
	}
}

func TestDepartmentDiffTakesOverOnlyWhatWasChosen(t *testing.T) {
	f := newDiffFixture(t)
	emp := f.env.Employee(t, "in-ops", f.o)

	renamed, moved, failed := f.apply(t, []int{f.p, f.w}, []int{f.o})
	if renamed != 2 || moved != 1 || len(failed) != 0 {
		t.Fatalf("renamed=%d moved=%d failed=%v", renamed, moved, failed)
	}
	if f.name(t, f.p) != "平台部" || f.name(t, f.w) != "钱包组" {
		t.Fatalf("names: %q %q", f.name(t, f.p), f.name(t, f.w))
	}
	if f.name(t, f.o) != "Ops" || f.parent(t, f.o) != f.w {
		t.Fatalf("Ops must move under Wallet but keep its name (it was not chosen): %q under %d", f.name(t, f.o), f.parent(t, f.o))
	}
	// what was not chosen is untouched, and the person went along with their department
	if f.parent(t, f.b) != f.a || f.name(t, f.d) != "数据" {
		t.Fatal("something that was not chosen changed")
	}
	if rows := f.departmentsOf(t, emp); len(rows) != 1 || rows[0] != f.o {
		t.Fatalf("the person stays in Ops: %v", rows)
	}
	// and what was taken over is no longer a difference
	got := f.diff(t)
	if _, still := got[f.p]; still && got[f.p].NameDiffers {
		t.Fatalf("Platform still differs: %+v", got[f.p])
	}
	if it := got[f.o]; it.Parent == "differs" {
		t.Fatalf("Ops still differs in place: %+v", it)
	}
}

func TestDepartmentDiffRefusesWhatIsNotADifferenceAnyMore(t *testing.T) {
	f := newDiffFixture(t)
	reasons := func(failed []map[string]any) map[int]string {
		m := map[int]string{}
		for _, x := range failed {
			m[int(x["department_id"].(float64))] = x["reason"].(string)
		}
		return m
	}

	// 数据 has nothing to take over; Platform's parent is unknown; A would move under its own sub-department;
	// 999999 is not a department
	renamed, moved, failed := f.apply(t, []int{f.d, 999999}, []int{f.p, f.a})
	if renamed != 0 || moved != 0 {
		t.Fatalf("renamed=%d moved=%d", renamed, moved)
	}
	got := reasons(failed)
	if got[f.d] != "not_listed" || got[999999] != "not_listed" || got[f.p] != "not_listed" || got[f.a] != "cycle" {
		t.Fatalf("reasons: %v", got)
	}
	if f.name(t, f.d) != "数据" || f.parent(t, f.a) != 0 || f.parent(t, f.p) != 0 {
		t.Fatal("a refused change was made")
	}

	// taking over the same name twice: the second time it is no longer a difference
	if r, _, fl := f.apply(t, []int{f.p}, nil); r != 1 || len(fl) != 0 {
		t.Fatalf("first: %d %v", r, fl)
	}
	if r, _, fl := f.apply(t, []int{f.p}, nil); r != 0 || len(fl) != 1 || fl[0]["reason"] != "not_listed" {
		t.Fatalf("second: %d %v", r, fl)
	}
}

// Several WeCom departments for one local department: which one to follow is not clear, so it is left out.
func TestDepartmentDiffLeavesOutADepartmentSeveralWeComOnesStandFor(t *testing.T) {
	f := newDiffFixture(t)
	f.stageDept(t, 30, "运营二组", 11)
	f.env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES (30, $1, 'test')`, f.o)

	if _, listed := f.diff(t)[f.o]; listed {
		t.Fatal("Ops is the stand-in for two WeCom departments and must not be listed")
	}
	if _, _, failed := f.apply(t, []int{f.o}, []int{f.o}); len(failed) != 2 {
		t.Fatalf("both choices must be refused: %v", failed)
	}
	if f.name(t, f.o) != "Ops" || f.parent(t, f.o) != 0 {
		t.Fatal("an ambiguous department was changed")
	}
}
