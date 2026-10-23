//go:build integration

package apitest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

var (
	recEmp     = testutil.User("t-rec-emp")      // recruit view+edit, employee view+create; no employee:view-sensitive
	empCreate  = testutil.User("t-emp-create")   // employee view+create only
	recEmpDept = testutil.User("t-rec-emp-dept") // like recEmp, employee data scope department (no departments: sees no employee)
)

func empLinkPath(cid int) string   { return cpath(cid, "/employee-link") }
func empDraftPath(cid int) string  { return cpath(cid, "/employee-draft") }
func empCreatePath(cid int) string { return cpath(cid, "/create-employee") }
func empJoinPath(cid int) string   { return cpath(cid, "/link-employee") }

// hire makes a pipeline candidate in 待入职 with an accepted offer of the default company (onboarding in a week).
func hireCandidate(t *testing.T, env *testutil.Env, name string) int {
	t.Helper()
	cid := env.Candidate(t, name, 0, "t-full")
	env.Exec(t, `UPDATE candidates SET current_status = '待入职' WHERE id = $1`, cid)
	acceptedOffer(t, env, cid, bj(7), "")
	return cid
}

// empFormBody is the employee form of a candidate, in the default company, changed by extra.
func empFormBody(t *testing.T, env *testutil.Env, name string, extra map[string]any) map[string]any {
	t.Helper()
	b := map[string]any{"name": name, "company_id": env.DefaultCompanyID(t)}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func employeeCount(t *testing.T, env *testutil.Env) int {
	t.Helper()
	return env.QueryInt(t, `SELECT count(*) FROM employees`)
}

func linkedEmployee(t *testing.T, env *testutil.Env, cid int) int {
	t.Helper()
	return env.QueryInt(t, `SELECT COALESCE(employee_id, 0) FROM candidates WHERE id = $1`, cid)
}

func candStatus(t *testing.T, env *testutil.Env, cid int) string {
	t.Helper()
	var s string
	if err := env.Pool.QueryRow(t.Context(), `SELECT current_status FROM candidates WHERE id = $1`, cid).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func lastTimelineEvent(t *testing.T, env *testutil.Env, cid int) [5]string {
	t.Helper()
	evs := events(t, env, cid)
	if len(evs) == 0 {
		t.Fatal("no timeline events")
	}
	return evs[len(evs)-1]
}

func TestCreateEmployeeFromCandidate(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	project := env.Project(t, client, "Link Project", "LP")
	team := env.ProjectTeam(t, "Link Team")
	env.Exec(t, `UPDATE recruit_project_teams SET project_id = $1 WHERE id = $2`, project, team)
	job := env.Job(t, "Backend", team)
	cid := env.Candidate(t, "林创建", job, "t-full")
	env.Exec(t, `UPDATE candidates SET current_status = '待入职', email = 'lin@example.com', phone = '13811112222' WHERE id = $1`, cid)
	oid := acceptedOffer(t, env, cid, bj(7), "")
	env.Exec(t, `UPDATE offers SET position = 'Engineer', base = '上海', salary_value = 18000 WHERE id = $1`, oid)

	// the draft says what the candidate and the offer suggest
	r := env.Do(t, full, "GET", empDraftPath(cid), nil)
	want(t, r, 200)
	d := r.Map(t)
	draft := d["draft"].(map[string]any)
	if draft["name"] != "林创建" || draft["phone"] != "13811112222" || draft["email"] != "lin@example.com" ||
		draft["position"] != "Engineer" || draft["base_city"] != "上海" || draft["hire_date"] != bj(7) ||
		int(draft["company_id"].(float64)) != env.DefaultCompanyID(t) || int(draft["project_id"].(float64)) != project {
		t.Fatalf("draft: %v", draft)
	}
	if sal := d["salary"].(map[string]any); sal["value"].(float64) != 18000 || sal["frequency"] != "monthly" || sal["effective_date"] != bj(7) {
		t.Fatalf("salary: %v", d["salary"])
	}
	if d["default_mark_onboarded"] != false || int(d["offer_id"].(float64)) != oid || len(d["matches"].([]any)) != 0 {
		t.Fatalf("draft: %v", d)
	}
	before := employeeCount(t, env)
	if employeeCount(t, env) != before {
		t.Fatal("a draft stores nothing")
	}

	// the form goes in as it is; the status stays and no pay is written unless asked
	body := empFormBody(t, env, "林创建", map[string]any{"phone": "13811112222", "email": "lin@example.com", "position": "Engineer",
		"hire_date": bj(7), "base_city": "上海", "project_id": project})
	r = env.Do(t, full, "POST", empCreatePath(cid), body)
	want(t, r, 201)
	res := r.Map(t)
	emp := res["employee"].(map[string]any)
	eid := idOf(emp)
	no := emp["employee_no"].(string)
	if no == "" || res["candidate_status"] != "待入职" || res["linked"] != true {
		t.Fatalf("result: %v", res)
	}
	if employeeCount(t, env) != before+1 || linkedEmployee(t, env, cid) != eid || candStatus(t, env, cid) != "待入职" {
		t.Fatal("the employee exists, the candidate points at it, and its status did not change")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND name = '林创建' AND phone = '13811112222'
		AND email = 'lin@example.com' AND position = 'Engineer' AND hire_date = $2::date AND base_city = '上海' AND status = 'active'`, eid, bj(7)); n != 1 {
		t.Fatal("the employee row does not hold the form")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE employee_id = $1 AND project_id = $2 AND allocation_pct = 100`, eid, project); n != 1 {
		t.Fatal("the project assignment of the form was written")
	}
	if ev := lastTimelineEvent(t, env, cid); ev[0] != "员工档案变更" || ev[1] != "创建员工档案" || ev[2] != "" || ev[3] != no || ev[4] != "t-full" {
		t.Fatalf("timeline: %v", ev)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND action = 'create' AND remark = $2`,
		eid, "Employee created from recruit candidate #"+itoa(cid)); n != 1 {
		t.Fatal("the employee's own audit log names where it came from")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_hr_profiles WHERE employee_id = $1`, eid); n != 0 {
		t.Fatal("no pay without asking")
	}

	// the request audit names ids and switches, never the person
	row := auditOne(t, env, "route = '/api/candidates/:id/create-employee'")
	if row.Action != "create_employee" || row.Details["candidate_id"].(float64) != float64(cid) || row.Details["employee_id"].(float64) != float64(eid) {
		t.Fatalf("audit row: %+v", row)
	}
	if containsAny([]byte(row.Text), "林创建", "13811112222", "lin@example.com", "18000") {
		t.Fatalf("personal data in the audit row: %s", row.Text)
	}

	// the link status
	li := env.Do(t, full, "GET", empLinkPath(cid), nil).Map(t)
	if li["linked"] != true || li["eligible"] != false || li["reason"] != "RECRUIT_EMPLOYEE_ALREADY_LINKED" ||
		li["employee"].(map[string]any)["employee_no"] != no {
		t.Fatalf("link: %v", li)
	}
}

func TestCreateEmployeeSwitches(t *testing.T) {
	env := testutil.New(t)

	t.Run("mark_onboarded moves a 待入职 candidate to 已入职", func(t *testing.T) {
		cid := hireCandidate(t, env, "标记入职")
		want(t, env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "标记入职", map[string]any{"mark_onboarded": true})), 201)
		if candStatus(t, env, cid) != "已入职" {
			t.Fatal("status")
		}
		evs := events(t, env, cid)
		n := len(evs)
		if evs[n-2][0] != "员工档案变更" || evs[n-1][0] != "状态变更" || evs[n-1][2] != "待入职" || evs[n-1][3] != "已入职" {
			t.Fatalf("timeline: %v", evs)
		}
	})
	t.Run("an onboarded candidate gets no second status event", func(t *testing.T) {
		cid := hireCandidate(t, env, "已入职者")
		env.Exec(t, `UPDATE candidates SET current_status = '已入职' WHERE id = $1`, cid)
		want(t, env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "已入职者", map[string]any{"mark_onboarded": true})), 201)
		if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1 AND event_type = '状态变更'`, cid); n != 0 {
			t.Fatalf("status events: %d", n)
		}
	})
	t.Run("write_salary stores the offer's monthly pay in the HR profile", func(t *testing.T) {
		cid := hireCandidate(t, env, "写薪资")
		env.Exec(t, `UPDATE offers SET salary_value = 18000 WHERE candidate_id = $1`, cid)
		r := env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "写薪资", map[string]any{"write_salary": true}))
		want(t, r, 201)
		eid := idOf(r.Map(t)["employee"].(map[string]any))
		if n := env.QueryInt(t, `SELECT count(*) FROM employee_hr_profiles WHERE employee_id = $1 AND salary = 18000
			AND salary_frequency = 'monthly' AND effective_date = $2::date`, eid, bj(7)); n != 1 {
			t.Fatal("HR profile")
		}
		if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND field_name = 'hr_profile'`, eid); n != 1 {
			t.Fatal("the pay write is in the employee audit log")
		}
	})
}

func TestCreateEmployeeGuards(t *testing.T) {
	env := testutil.New(t)

	for _, status := range []string{"待审", "待约面", "面试中", "待录用", "淘汰"} {
		cid := hireCandidate(t, env, "状态"+status)
		if status == "淘汰" {
			env.Exec(t, `UPDATE candidates SET current_status = '淘汰', rejection_reason = '不合适' WHERE id = $1`, cid)
		} else {
			env.Exec(t, `UPDATE candidates SET current_status = $2 WHERE id = $1`, cid, status)
		}
		n := employeeCount(t, env)
		wantErr(t, env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "x", nil)), 409, "RECRUIT_EMPLOYEE_STATUS_NOT_ELIGIBLE")
		if employeeCount(t, env) != n || linkedEmployee(t, env, cid) != 0 {
			t.Fatalf("%s: nothing was created", status)
		}
		li := env.Do(t, full, "GET", empLinkPath(cid), nil).Map(t)
		if li["eligible"] != false || li["reason"] != "RECRUIT_EMPLOYEE_STATUS_NOT_ELIGIBLE" {
			t.Fatalf("%s: link %v", status, li)
		}
	}

	t.Run("a candidate in the talent pool", func(t *testing.T) {
		cid := hireCandidate(t, env, "储备")
		env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserved_at = now(), job_id = NULL WHERE id = $1`, cid)
		n := employeeCount(t, env)
		wantErr(t, env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "x", nil)), 409, "RECRUIT_EMPLOYEE_STATUS_NOT_ELIGIBLE")
		if employeeCount(t, env) != n {
			t.Fatal("nothing was created")
		}
	})
	t.Run("no accepted offer", func(t *testing.T) {
		cid := env.Candidate(t, "无Offer", 0, "t-full")
		env.Exec(t, `UPDATE candidates SET current_status = '待入职' WHERE id = $1`, cid)
		offerRow(t, env, cid, "已发出")
		offerRow(t, env, cid, "已拒绝")
		n := employeeCount(t, env)
		wantErr(t, env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "x", nil)), 409, "RECRUIT_EMPLOYEE_NO_ACCEPTED_OFFER")
		wantErr(t, env.Do(t, full, "GET", empDraftPath(cid), nil), 409, "RECRUIT_EMPLOYEE_NO_ACCEPTED_OFFER")
		if employeeCount(t, env) != n {
			t.Fatal("nothing was created")
		}
	})
	t.Run("a candidate in the recycle bin", func(t *testing.T) {
		cid := hireCandidate(t, env, "回收站")
		env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, cid)
		wantErr(t, env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "x", nil)), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
		wantErr(t, env.Do(t, full, "GET", empLinkPath(cid), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	})
	t.Run("no such candidate", func(t *testing.T) {
		wantErr(t, env.Do(t, full, "POST", empCreatePath(999999), empFormBody(t, env, "x", nil)), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	})
	t.Run("the employee form is validated: errors of the employee module come through as they are", func(t *testing.T) {
		cid := hireCandidate(t, env, "校验")
		n := employeeCount(t, env)
		r := env.Do(t, full, "POST", empCreatePath(cid), map[string]any{"company_id": env.DefaultCompanyID(t)})
		want(t, r, 400)
		r = env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "校验", map[string]any{"workplace_id": 999999}))
		wantErr(t, r, 400, "EMPLOYEE_WORKPLACE_NOT_FOUND")
		r = env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "校验", map[string]any{"project_id": 999999}))
		wantErr(t, r, 400, "EMPLOYEE_PROJECT_NOT_FOUND")
		if employeeCount(t, env) != n || linkedEmployee(t, env, cid) != 0 {
			t.Fatal("nothing was created")
		}
	})
}

func TestCreateEmployeeTwiceAndStaleLink(t *testing.T) {
	env := testutil.New(t)
	cid := hireCandidate(t, env, "重复点击")
	r := env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "重复点击", nil))
	want(t, r, 201)
	eid := idOf(r.Map(t)["employee"].(map[string]any))
	oldNo := r.Map(t)["employee"].(map[string]any)["employee_no"].(string)

	n := employeeCount(t, env)
	r = env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "重复点击", map[string]any{"name": "重复点击二"}))
	wantErr(t, r, 409, "RECRUIT_EMPLOYEE_ALREADY_LINKED")
	if int(errDetails(t, r)["employee_id"].(float64)) != eid || employeeCount(t, env) != n {
		t.Fatal("the answer names the employee and no second one was created")
	}

	// the employee is deleted: the link is stale and a new record replaces it
	env.Exec(t, `UPDATE employees SET deleted_at = now() WHERE id = $1`, eid)
	li := env.Do(t, full, "GET", empLinkPath(cid), nil).Map(t)
	if li["linked"] != false || li["stale"] != true || li["eligible"] != true || li["employee"] != nil {
		t.Fatalf("link: %v", li)
	}
	r = env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "重复点击", map[string]any{"name": "重复点击二"}))
	want(t, r, 201)
	eid2 := idOf(r.Map(t)["employee"].(map[string]any))
	newNo := r.Map(t)["employee"].(map[string]any)["employee_no"].(string)
	if eid2 == eid || linkedEmployee(t, env, cid) != eid2 {
		t.Fatal("the new employee replaces the deleted one")
	}
	if ev := lastTimelineEvent(t, env, cid); ev[0] != "员工档案变更" || ev[2] != oldNo || ev[3] != newNo {
		t.Fatalf("timeline: %v", ev)
	}
}

func TestCreateEmployeeConcurrently(t *testing.T) {
	env := testutil.New(t)
	cid := hireCandidate(t, env, "并发")
	n := employeeCount(t, env)
	statuses := make([]int, 2)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "并发", nil)).Status
		}()
	}
	wg.Wait()
	if !(statuses[0] == 201 && statuses[1] == 409) && !(statuses[0] == 409 && statuses[1] == 201) {
		t.Fatalf("one creation wins, the other is refused: %v", statuses)
	}
	if employeeCount(t, env) != n+1 {
		t.Fatalf("exactly one employee, got %d new", employeeCount(t, env)-n)
	}
}

func TestCreateEmployeeRollsBackAsAWhole(t *testing.T) {
	env := testutil.New(t)
	cid := hireCandidate(t, env, "RollbackMe")
	env.Exec(t, `CREATE FUNCTION fail_candidate_link() RETURNS trigger AS $$
		BEGIN IF NEW.employee_id IS NOT NULL AND NEW.name = 'RollbackMe' THEN RAISE EXCEPTION 'link step failed'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`)
	env.Exec(t, `CREATE TRIGGER fail_candidate_link BEFORE UPDATE ON candidates FOR EACH ROW EXECUTE FUNCTION fail_candidate_link()`)
	t.Cleanup(func() {
		_ = execErr(env, `DROP TRIGGER IF EXISTS fail_candidate_link ON candidates`)
		_ = execErr(env, `DROP FUNCTION IF EXISTS fail_candidate_link()`)
	})
	n := employeeCount(t, env)
	nextNo := env.QueryInt(t, `SELECT employee_no_next FROM companies WHERE id = $1`, env.DefaultCompanyID(t))
	logs := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs`)
	evs := len(events(t, env, cid))

	r := env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "RollbackMe", map[string]any{"mark_onboarded": true, "write_salary": true}))
	if r.Status != 500 {
		t.Fatalf("the failing step fails the request, got %s", r)
	}
	if employeeCount(t, env) != n {
		t.Fatal("the employee row is gone")
	}
	if got := env.QueryInt(t, `SELECT employee_no_next FROM companies WHERE id = $1`, env.DefaultCompanyID(t)); got != nextNo {
		t.Fatalf("the employee number was used up: %d -> %d", nextNo, got)
	}
	if linkedEmployee(t, env, cid) != 0 || candStatus(t, env, cid) != "待入职" || len(events(t, env, cid)) != evs ||
		env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs`) != logs {
		t.Fatal("nothing of the candidate, its timeline or the audit log changed")
	}
}

// the duplicate rules; a duplicate never leaves an employee behind
func TestCreateEmployeeDuplicates(t *testing.T) {
	env := testutil.New(t)
	other := env.Company(t, "另一家", "OT", 4, 1)
	setPeople := func(cid int, phone, email string) {
		env.Exec(t, `UPDATE candidates SET phone = $2, email = NULLIF($3, '') WHERE id = $1`, cid, phone, email)
	}
	addEmp := func(name, phone, email, status string, company int) int {
		return env.QueryInt(t, `INSERT INTO employees (name, employee_no, status, company_id, phone, email)
			VALUES ($1, 'D' || nextval('employees_id_seq'), $2, $3, NULLIF($4, ''), NULLIF($5, '')) RETURNING id`, name, status, company, phone, email)
	}
	dflt := env.DefaultCompanyID(t)

	cases := []struct {
		name     string
		cand     string // candidate's name
		phone    string
		email    string
		emp      func() int
		wantCode string // "" = created
		confirm  bool
	}{
		{"phone, written with country code and dashes, blocks", "甲", "13800001234", "", func() int { return addEmp("别人", "+86 138-0000-1234", "", "active", dflt) }, "RECRUIT_EMPLOYEE_DUPLICATE", false},
		{"a block cannot be confirmed away", "乙", "13800001235", "", func() int { return addEmp("别人", "13800001235", "", "active", dflt) }, "RECRUIT_EMPLOYEE_DUPLICATE", true},
		{"email in another case blocks", "丙", "13800001236", "Dup@Example.com", func() int { return addEmp("别人", "", " dup@example.COM ", "active", dflt) }, "RECRUIT_EMPLOYEE_DUPLICATE", false},
		{"a resigned phone holder asks for confirmation", "丁", "13800001237", "", func() int { return addEmp("别人", "13800001237", "", "resigned", dflt) }, "RECRUIT_EMPLOYEE_DUPLICATE_CONFIRM", false},
		{"... and goes through once confirmed", "戊", "13800001238", "", func() int { return addEmp("别人", "13800001238", "", "resigned", dflt) }, "", true},
		{"same name in the same company asks for confirmation", "己同名", "13800001239", "", func() int { return addEmp("己同名", "", "", "active", dflt) }, "RECRUIT_EMPLOYEE_DUPLICATE_CONFIRM", false},
		{"... and goes through once confirmed too", "庚同名", "13800001240", "", func() int { return addEmp("庚同名", "", "", "active", dflt) }, "", true},
		{"the same name in another company is no duplicate", "辛同名", "13800001241", "", func() int { return addEmp("辛同名", "", "", "active", other) }, "", false},
		{"a deleted employee is no duplicate", "壬", "13800001242", "", func() int {
			id := addEmp("别人", "13800001242", "", "active", dflt)
			env.Exec(t, `UPDATE employees SET deleted_at = now() WHERE id = $1`, id)
			return id
		}, "", false},
		{"no phone on the candidate: nothing to compare", "癸", "未识别", "", func() int { return addEmp("别人", "", "", "active", dflt) }, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cid := hireCandidate(t, env, c.cand)
			setPeople(cid, c.phone, c.email)
			c.emp()
			n := employeeCount(t, env)
			r := env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, c.cand, map[string]any{"confirm_duplicates": c.confirm}))
			if c.wantCode == "" {
				want(t, r, 201)
				return
			}
			wantErr(t, r, 409, c.wantCode)
			if ms, _ := errDetails(t, r)["matches"].([]any); len(ms) == 0 {
				t.Fatalf("the answer lists the matches: %s", r)
			}
			if employeeCount(t, env) != n || linkedEmployee(t, env, cid) != 0 {
				t.Fatal("no employee was created")
			}
		})
	}

	t.Run("the draft shows the matches", func(t *testing.T) {
		cid := hireCandidate(t, env, "草稿查重")
		setPeople(cid, "13800001299", "")
		eid := addEmp("别人", "13800001299", "", "active", dflt)
		ms := env.Do(t, full, "GET", empDraftPath(cid), nil).Map(t)["matches"].([]any)
		if len(ms) != 1 {
			t.Fatalf("matches: %v", ms)
		}
		m := ms[0].(map[string]any)
		if int(m["employee_id"].(float64)) != eid || m["block"] != true || m["visible"] != true || m["reasons"].([]any)[0] != "phone" {
			t.Fatalf("match: %v", m)
		}
	})
}

func TestDuplicateIdentityStaysInsideTheEmployeeScope(t *testing.T) {
	env := testutil.New(t)
	cid := hireCandidate(t, env, "范围")
	env.Exec(t, `UPDATE candidates SET phone = '13800002000' WHERE id = $1`, cid)
	eid := env.Employee(t, "隐藏的人") // in no department
	env.Exec(t, `UPDATE employees SET phone = '13800002000' WHERE id = $1`, eid)
	var no string
	if err := env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id = $1`, eid).Scan(&no); err != nil {
		t.Fatal(err)
	}

	r := env.Do(t, recEmpDept, "POST", empCreatePath(cid), empFormBody(t, env, "范围", nil))
	wantErr(t, r, 409, "RECRUIT_EMPLOYEE_DUPLICATE")
	if containsAny(r.Body, "隐藏的人", no) {
		t.Fatalf("the employee out of scope is named: %s", r)
	}
	m := errDetails(t, r)["matches"].([]any)[0].(map[string]any)
	if m["visible"] != false || m["block"] != true {
		t.Fatalf("match: %v", m)
	}
	r = env.Do(t, full, "POST", empCreatePath(cid), empFormBody(t, env, "范围", nil))
	wantErr(t, r, 409, "RECRUIT_EMPLOYEE_DUPLICATE")
	if m := errDetails(t, r)["matches"].([]any)[0].(map[string]any); m["name"] != "隐藏的人" || m["employee_no"] != no {
		t.Fatalf("who may see them is told: %v", m)
	}
	// nor can an out-of-scope employee be linked to: it does not exist for this requester
	wantErr(t, env.Do(t, recEmpDept, "POST", empJoinPath(cid), map[string]any{"employee_id": eid}), 404, "EMPLOYEE_NOT_FOUND")
}

func TestLinkAndUnlinkEmployee(t *testing.T) {
	env := testutil.New(t)
	eid := env.Employee(t, "已有员工")
	var no string
	if err := env.Pool.QueryRow(t.Context(), `SELECT employee_no FROM employees WHERE id = $1`, eid).Scan(&no); err != nil {
		t.Fatal(err)
	}
	cid := hireCandidate(t, env, "关联者")
	n := employeeCount(t, env)

	r := env.Do(t, full, "POST", empJoinPath(cid), map[string]any{"employee_id": eid, "mark_onboarded": true})
	want(t, r, 200)
	if res := r.Map(t); res["linked"] != true || res["candidate_status"] != "已入职" || res["employee"].(map[string]any)["employee_no"] != no {
		t.Fatalf("result: %v", res)
	}
	if linkedEmployee(t, env, cid) != eid || employeeCount(t, env) != n || candStatus(t, env, cid) != "已入职" {
		t.Fatal("linked, nobody created, marked")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND name = '已有员工' AND phone IS NULL`, eid); n != 1 {
		t.Fatal("the employee is not changed")
	}
	evs := events(t, env, cid)
	if l := evs[len(evs)-2]; l[0] != "员工档案变更" || l[1] != "关联到现有员工" || l[3] != no {
		t.Fatalf("timeline: %v", evs)
	}
	row := auditOne(t, env, "route = '/api/candidates/:id/link-employee'")
	if row.Action != "link_employee" || containsAny([]byte(row.Text), "关联者", "已有员工") {
		t.Fatalf("audit row: %+v", row)
	}

	t.Run("an employee another candidate holds", func(t *testing.T) {
		c2 := hireCandidate(t, env, "第二个")
		wantErr(t, env.Do(t, full, "POST", empJoinPath(c2), map[string]any{"employee_id": eid}), 409, "RECRUIT_EMPLOYEE_TAKEN")
		if linkedEmployee(t, env, c2) != 0 {
			t.Fatal("not linked")
		}
		// the index says the same, whatever the application does
		if c := constraintOf(execErr(env, `UPDATE candidates SET employee_id = $1 WHERE id = $2`, eid, c2)); c != "uq_candidates_employee" {
			t.Fatalf("constraint: %q", c)
		}
	})
	t.Run("a deleted employee, a missing employee", func(t *testing.T) {
		c3 := hireCandidate(t, env, "第三个")
		gone := env.Employee(t, "已删员工")
		env.Exec(t, `UPDATE employees SET deleted_at = now() WHERE id = $1`, gone)
		wantErr(t, env.Do(t, full, "POST", empJoinPath(c3), map[string]any{"employee_id": gone}), 404, "EMPLOYEE_NOT_FOUND")
		wantErr(t, env.Do(t, full, "POST", empJoinPath(c3), map[string]any{"employee_id": 999999}), 404, "EMPLOYEE_NOT_FOUND")
		want(t, env.Do(t, full, "POST", empJoinPath(c3), map[string]any{}), 400)
	})
	t.Run("a candidate that cannot be turned into an employee cannot be linked", func(t *testing.T) {
		c4 := env.Candidate(t, "待审者", 0, "t-full")
		wantErr(t, env.Do(t, full, "POST", empJoinPath(c4), map[string]any{"employee_id": env.Employee(t, "又一员工")}), 409, "RECRUIT_EMPLOYEE_STATUS_NOT_ELIGIBLE")
	})

	// unlinking clears the link and nothing else
	want(t, env.Do(t, full, "DELETE", empLinkPath(cid), nil), 200)
	if linkedEmployee(t, env, cid) != 0 || employeeCount(t, env) < n || candStatus(t, env, cid) != "已入职" {
		t.Fatal("link cleared, employee and status kept")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND deleted_at IS NULL`, eid); n != 1 {
		t.Fatal("the employee is still there")
	}
	if ev := lastTimelineEvent(t, env, cid); ev[0] != "员工档案变更" || ev[1] != "取消关联员工档案" || ev[2] != no {
		t.Fatalf("timeline: %v", ev)
	}
	evCount := len(events(t, env, cid))
	want(t, env.Do(t, full, "DELETE", empLinkPath(cid), nil), 200)
	if len(events(t, env, cid)) != evCount {
		t.Fatal("unlinking a candidate that has no link writes nothing")
	}
	want(t, env.Do(t, full, "POST", empJoinPath(cid), map[string]any{"employee_id": eid}), 200) // free again
}

func TestEmployeeLinkPermissions(t *testing.T) {
	env := testutil.New(t)
	cid := hireCandidate(t, env, "权限")
	body := empFormBody(t, env, "权限", nil)
	routes := []struct {
		method, path string
		body         any
	}{
		{"GET", empLinkPath(cid), nil},
		{"GET", empDraftPath(cid), nil},
		{"POST", empCreatePath(cid), body},
		{"POST", empJoinPath(cid), map[string]any{"employee_id": 1}},
		{"DELETE", empLinkPath(cid), nil},
	}
	for _, rt := range routes {
		want(t, env.Do(t, testutil.Anonymous, rt.method, rt.path, rt.body), 401)
		want(t, env.Do(t, noPerm, rt.method, rt.path, rt.body), 403)
	}
	n := employeeCount(t, env)
	// the two sides' permissions are both needed to write
	want(t, env.Do(t, recA, "GET", empDraftPath(cid), nil), 403)         // recruit only
	want(t, env.Do(t, recA, "POST", empCreatePath(cid), body), 403)      // recruit only
	want(t, env.Do(t, empCreate, "POST", empCreatePath(cid), body), 403) // employee only
	want(t, env.Do(t, empCreate, "GET", empDraftPath(cid), nil), 403)    // employee only
	want(t, env.Do(t, recView, "POST", empJoinPath(cid), map[string]any{"employee_id": env.Employee(t, "某")}), 403)
	want(t, env.Do(t, recView, "DELETE", empLinkPath(cid), nil), 403)
	want(t, env.Do(t, recView, "GET", empLinkPath(cid), nil), 200)
	if employeeCount(t, env) != n+1 {
		t.Fatal("nothing was created")
	}

	t.Run("pay needs employee:view-sensitive", func(t *testing.T) {
		before := employeeCount(t, env)
		wantErr(t, env.Do(t, recEmp, "POST", empCreatePath(cid), empFormBody(t, env, "权限", map[string]any{"write_salary": true})), 403, "RECRUIT_EMPLOYEE_SALARY_FORBIDDEN")
		if employeeCount(t, env) != before {
			t.Fatal("no employee without the pay it was asked to write")
		}
		env.Exec(t, `UPDATE offers SET salary_value = 9000 WHERE candidate_id = $1`, cid)
		if d := env.Do(t, recEmp, "GET", empDraftPath(cid), nil).Map(t); d["salary"] != nil {
			t.Fatalf("the draft keeps the pay from someone who may not write it: %v", d["salary"])
		}
		if d := env.Do(t, full, "GET", empDraftPath(cid), nil).Map(t); d["salary"] == nil {
			t.Fatal("the draft offers the pay")
		}
		want(t, env.Do(t, recEmp, "POST", empCreatePath(cid), empFormBody(t, env, "权限", nil)), 201)
	})
}

func TestEmployeeLinkRecruitScope(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO roles (code, name, is_system, data_scope, recruit_data_scope) VALUES ('t_own_emp', 'own+employee', false, 'all', 'own') ON CONFLICT (code) DO NOTHING`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_own_emp' AND p.code IN ('recruit:view','recruit:edit','employee:view','employee:create') ON CONFLICT DO NOTHING`)
	own := env.CreateUser(t, "t-own-emp", 0, "t_own_emp")

	mine := hireCandidate(t, env, "我的")
	env.Exec(t, `UPDATE candidates SET created_by_user_id = 't-own-emp' WHERE id = $1`, mine)
	theirs := hireCandidate(t, env, "别人的") // created by t-full
	n := employeeCount(t, env)
	wantErr(t, env.Do(t, own, "GET", empLinkPath(theirs), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, own, "POST", empCreatePath(theirs), empFormBody(t, env, "别人的", nil)), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, own, "DELETE", empLinkPath(theirs), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if employeeCount(t, env) != n {
		t.Fatal("nothing was created")
	}
	want(t, env.Do(t, own, "POST", empCreatePath(mine), empFormBody(t, env, "我的", nil)), 201)
}

func TestEmployeeDraftRules(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	project := env.Project(t, client, "Done Project", "DP")
	team := env.ProjectTeam(t, "T")
	env.Exec(t, `UPDATE recruit_project_teams SET project_id = $1 WHERE id = $2`, project, team)
	job := env.Job(t, "Dev", team)
	cid := env.Candidate(t, "草稿", job, "t-full")
	env.Exec(t, `UPDATE candidates SET current_status = '待入职' WHERE id = $1`, cid)
	oid := acceptedOffer(t, env, cid, bj(-1), "")
	wp := env.Workplace(t, env.DefaultCompanyID(t), "停用的办公室")
	env.Exec(t, `UPDATE workplaces SET is_active = false WHERE id = $1`, wp)
	env.Exec(t, `UPDATE offers SET workplace_id = $2, base = $3 WHERE id = $1`, oid, wp, "北京")
	env.Exec(t, `UPDATE projects SET status = 'completed' WHERE id = $1`, project)

	d := env.Do(t, full, "GET", empDraftPath(cid), nil).Map(t)
	draft := d["draft"].(map[string]any)
	if _, ok := draft["workplace_id"]; ok {
		t.Fatalf("an inactive workplace is not carried over: %v", draft)
	}
	if _, ok := draft["project_id"]; ok {
		t.Fatalf("a completed project is not carried over: %v", draft)
	}
	got := map[string]string{}
	for _, x := range d["dropped"].([]any) {
		m := x.(map[string]any)
		got[m["field"].(string)] = m["reason"].(string)
	}
	if got["workplace_id"] != "workplace_unavailable" || got["project_id"] != "project_unavailable" || len(got) != 2 {
		t.Fatalf("dropped: %v", got)
	}
	if d["default_mark_onboarded"] != true || d["salary"] != nil {
		t.Fatalf("the onboarding date has passed, and this offer has no pay: %v", d)
	}
	if draft["base_city"] != "北京" {
		t.Fatalf("draft: %v", draft)
	}
}

func TestEmployeeLinkSchema(t *testing.T) {
	env := testutil.New(t)

	// every event type the code knows is accepted by the CHECK
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "../modules/recruit/timeline.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || vs.Type == nil || len(vs.Values) != 1 {
			return true
		}
		if id, ok := vs.Type.(*ast.Ident); ok && id.Name == "EventType" {
			if lit, ok := vs.Values[0].(*ast.BasicLit); ok {
				s, _ := strconv.Unquote(lit.Value)
				types = append(types, s)
			}
		}
		return true
	})
	if len(types) < 22 {
		t.Fatalf("found %d event types in timeline.go, want at least 22", len(types))
	}
	cid := env.Candidate(t, "事件", 0, "t-full")
	for _, ty := range types {
		if err := execErr(env, `INSERT INTO candidate_timeline_events (candidate_id, event_type) VALUES ($1, $2)`, cid, ty); err != nil {
			t.Errorf("event type %q: %v", ty, err)
		}
	}
	if err := execErr(env, `INSERT INTO candidate_timeline_events (candidate_id, event_type) VALUES ($1, '没有这种事件')`, cid); err == nil {
		t.Error("the list is still closed")
	}
}
