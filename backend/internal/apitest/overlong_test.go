//go:build integration

package apitest

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// overlong is longer than every length-limited column (the longest, audit_events.query, is 1000 characters).
var overlong = strings.Repeat("长", 1001)

// writeCase is one write route of the over-long test: a body that the route accepts as it is (every string field the
// request type has, with a valid value), and the path, made fresh for each request where the route changes the state
// of its target (resigning, leaving, ...). "#N#" in a string is replaced with a number unique to the request, so
// that unique names never collide.
type writeCase struct {
	route string // "METHOD /api/path/:param" as gin registers it
	path  func() string
	body  map[string]any
	ok    int                   // the status of the body as it is (it must be a valid request, or the over-long ones prove nothing)
	extra func() map[string]any // fields made fresh for each request (a new employee to assign, ...)
	user  string                // the user who sends it ("" = the admin)
}

// noStringInput are the write routes whose request has no free-text field (ids, numbers, booleans or nothing at all),
// so there is nothing over-long to send.
var noStringInput = map[string]string{
	"PUT /api/departments/reorder":                  "ids and orders",
	"PUT /api/departments/:id/move":                 "ids",
	"POST /api/candidates/trash/restore":            "ids",
	"POST /api/candidates/:id/restore":              "no body",
	"POST /api/users/:id/invitation":                "no body",
	"PUT /api/users/:id/roles":                      "role ids",
	"POST /api/auth/logout":                         "no body",
	"PUT /api/wecom/approvals/:id/cancel":           "no body",
	"PUT /api/wecom/calendar/events/:id/cancel":     "no body",
	"PUT /api/wecom/calendar/events/:id/complete":   "no body",
	"POST /api/wecom/calendar/events/:id/attendees": "an employee id",
	"POST /api/wecom/sync/departments":              "no body",
	"POST /api/wecom/sync/employees":                "no body",
	"POST /api/wecom/sync/pending/:id/approve":      "no body",
	"POST /api/wecom/sync/pending/:id/reject":       "no body",
	"POST /api/wecom/sync/pending/approve-all-new":  "a sync record id",
	"PUT /api/wecom/sync/department-map":            "ids",
	"POST /api/wecom/sync/department-map/employees": "no body",
	"POST /api/wecom/sync/department-diff":          "ids",
	"PUT /api/position-configs/reorder":             "ids and orders",
	"POST /api/base-cities/reorder":                 "ids",
	"PUT /api/tech-stack-configs/reorder":           "ids and orders",
	"POST /api/employees/:id/departments":           "ids",
	"POST /api/allocations/adjustments/:id/approve": "no body",
	"POST /api/allocations/rebalance":               "ids and percentages",
	"POST /api/allocations/recalculate":             "no body",
	"POST /api/settlement/months/:month/close":      "no body",
	"PUT /api/invoices/:id/project":                 "a project id",

	"POST /api/candidates/:id/interviews/:iid/feedback-token": "a boolean",
	"POST /api/candidates/:id/link-employee":                  "an employee id and a boolean",
}

// notFuzzed are the write routes this test cannot drive, and where they are covered instead.
var notFuzzed = map[string]string{
	"POST /api/employees/:id/discipline-records/:record_id/attachments": "a multipart file, its name is shortened to the column: TestDisciplineAttachmentWithAnOverlongNameIsStored",
	"POST /api/wecom/callback":               "encrypted XML from WeCom: audit_wecom_callback_test.go, wecom tests",
	"POST /api/auth/activate/:token/begin":   "WebAuthn ceremony (no free text stored): activation_test.go",
	"POST /api/auth/activate/:token/finish":  "WebAuthn ceremony; its name: TestAPasskeyNameLongerThanItsColumnIsRefusedAndTheLinkStillWorks",
	"POST /api/auth/activate/:token/wecom":   "a WeCom code, checked by WeCom: activation_test.go",
	"POST /api/auth/passkey/login/begin":     "WebAuthn ceremony",
	"POST /api/auth/passkey/login/finish":    "WebAuthn ceremony",
	"POST /api/auth/passkey/register/begin":  "WebAuthn ceremony",
	"POST /api/auth/passkey/register/finish": "WebAuthn ceremony; its name: TestAPasskeyNameLongerThanItsColumnIsRefusedAndTheLinkStillWorks",
	"POST /api/auth/me/wecom/bind":           "a WeCom code, checked by WeCom: wecom_login_test.go",
	"POST /api/auth/refresh":                 "a refresh token, only looked up",
	"POST /api/auth/login":                   "a WeCom code, checked by WeCom: wecom_login_test.go",
	"POST /api/wecom/approvals":              "sends the approval to WeCom (not faked): errors_wecom_test.go",
	"POST /api/wecom/notifications":          "sends the message to WeCom (not faked): errors_wecom_test.go",
}

// Every write route answers an over-long string in any of its string fields with a client error, never with a 500
// (the database refusing a value longer than its column). The routes are read from the engine, so a new write route
// fails here until it is listed.
func TestWriteRoutesNeverAnswerOverlongStringsWith500(t *testing.T) {
	env := testutil.New(t)
	cases := append(overlongCases(t, env), offerOverlongCases(t, env)...)
	cases = append(cases, poolOverlongCases(t, env)...) // M5 (overlong_pool_test.go)
	cases = append(cases, reportOverlongCases(t, env)...)
	cases = append(cases, examOverlongCases(t, env)...)

	byRoute := map[string]*writeCase{}
	for i := range cases {
		byRoute[cases[i].route] = &cases[i]
	}
	var missing []string
	for _, r := range env.Engine.Routes() {
		if r.Method != "POST" && r.Method != "PUT" && r.Method != "PATCH" {
			continue
		}
		key := r.Method + " " + r.Path
		if byRoute[key] == nil && noStringInput[key] == "" && notFuzzed[key] == "" {
			missing = append(missing, key)
		}
	}
	routes := map[string]bool{}
	for _, r := range env.Engine.Routes() {
		routes[r.Method+" "+r.Path] = true
	}
	for _, list := range []map[string]string{noStringInput, notFuzzed} {
		for key := range list {
			if !routes[key] {
				missing = append(missing, key+" (listed, but there is no such route)")
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("write routes with no over-long case (add one, or list them in noStringInput / notFuzzed):\n%s", strings.Join(missing, "\n"))
	}

	seq := 0
	send := func(c *writeCase, body any) *testutil.Resp {
		seq++
		if c.extra != nil {
			m := withLeaf(body, "", "").(map[string]any)
			for k, v := range c.extra() {
				m[k] = v
			}
			body = m
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		raw = []byte(strings.ReplaceAll(string(raw), "#N#", fmt.Sprintf("%04d", seq)))
		method, _, _ := strings.Cut(c.route, " ")
		id := testutil.Admin
		if c.user != "" {
			id = testutil.User(c.user)
		}
		return env.DoRaw(t, id, method, c.path(), "application/json", raw)
	}
	for i := range cases {
		c := &cases[i]
		if r := send(c, c.body); r.Status != c.ok {
			t.Errorf("%s: the valid body answered %s, want %d", c.route, r, c.ok)
			continue
		} else if strings.Contains(string(r.Body), `"action":"error"`) { // an import answers 200 with its failed rows
			t.Errorf("%s: a row of the valid body failed: %s", c.route, r)
			continue
		}
		for _, leaf := range stringLeaves(c.body, "") {
			r := send(c, withLeaf(c.body, leaf, overlong))
			if r.Status >= 500 {
				t.Errorf("%s: an over-long %s answered %s", c.route, leaf, r)
			}
			// an import answers 200 with an error per row: a row that failed on the database says only IMPORT_ROW_FAILED
			if strings.Contains(string(r.Body), "IMPORT_ROW_FAILED") {
				t.Errorf("%s: an over-long %s failed its row on the database (IMPORT_ROW_FAILED)", c.route, leaf)
			}
		}
	}
}

// stringLeaves lists the paths ("a.b", "rows.0.name") of the string values in v.
func stringLeaves(v any, prefix string) []string {
	join := func(k string) string {
		if prefix == "" {
			return k
		}
		return prefix + "." + k
	}
	var out []string
	switch x := v.(type) {
	case string:
		out = append(out, prefix)
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, stringLeaves(x[k], join(k))...)
		}
	case []any:
		for i, e := range x {
			out = append(out, stringLeaves(e, join(fmt.Sprint(i)))...)
		}
	}
	return out
}

// withLeaf is a deep copy of v with the string at path replaced ("" = only the copy).
func withLeaf(v any, path, value string) any {
	raw, _ := json.Marshal(v)
	var cp any
	_ = json.Unmarshal(raw, &cp)
	if path == "" {
		return cp
	}
	parts := strings.Split(path, ".")
	cur := cp
	for i, p := range parts {
		last := i == len(parts)-1
		switch x := cur.(type) {
		case map[string]any:
			if last {
				x[p] = value
			} else {
				cur = x[p]
			}
		case []any:
			var idx int
			fmt.Sscan(p, &idx)
			if last {
				x[idx] = value
			} else {
				cur = x[idx]
			}
		}
	}
	return cp
}

func fixed(p string) func() string { return func() string { return p } }

func overlongCases(t *testing.T, env *testutil.Env) []writeCase {
	// configuration the per-test reset keeps (position_configs "test-%" are reset): removed before and after
	cleanup := func() {
		env.Exec(t, `DELETE FROM tech_stack_configs WHERE name LIKE 'test-%'`)
		env.Exec(t, `DELETE FROM asset_categories WHERE name LIKE 'test-%'`)
		env.Exec(t, `DELETE FROM roles WHERE code LIKE 'test_ovl%'`)
	}
	cleanup()
	t.Cleanup(cleanup)
	cid := env.DefaultCompanyID(t)
	dept := env.Department(t, "超长部门", 0)
	env.Department(t, "超长导入上级", 0)
	env.Client(t, "超长导入客户")
	env.Workplace(t, cid, "超长导入职场")
	otherCompany := env.Company(t, "超长其他公司", "O", 4, 1)
	emp := env.Employee(t, "超长员工", dept)
	client := env.Client(t, "超长客户")
	env.Department(t, "T-BU", 0) // the BU the import row names
	project := env.Project(t, client, "超长项目", "OVL-1")
	project2 := env.Project(t, client, "超长项目二", "OVL-2")
	workplace := env.Workplace(t, cid, "超长职场")
	seller := env.InvoiceSeller(t, "超长卖方", true)
	team := env.ProjectTeam(t, "超长团队")
	job := env.Job(t, "超长岗位", team)
	cand := env.Candidate(t, "超长候选人", job, "")
	job2 := env.Job(t, "超长岗位二", team)
	city := env.QueryInt(t, `SELECT id FROM base_cities WHERE deleted_at IS NULL ORDER BY id LIMIT 1`)
	position := env.QueryInt(t, `INSERT INTO position_configs (name, category) VALUES ('test-超长职位', 'tech') RETURNING id`)
	tech := env.QueryInt(t, `INSERT INTO tech_stack_configs (name) VALUES ('test-超长技术') RETURNING id`)
	category := env.QueryInt(t, `INSERT INTO asset_categories (name) VALUES ('test-超长类别') RETURNING id`)
	role := env.QueryInt(t, `INSERT INTO roles (code, name, description, data_scope) VALUES ('test_ovl_role', '超长角色', '', 'all') RETURNING id`)
	env.Exec(t, `INSERT INTO users (id, name, status, username, auth_type) VALUES ('ovl-user', '超长用户', 'active', 'ovl_user', 'local')`)
	party := idOf(func() map[string]any {
		r := env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "超长客户方", "address": "地址"})
		want(t, r, 201)
		return r.Map(t)
	}())
	event := idOf(func() map[string]any {
		r := env.Do(t, testutil.Admin, "POST", "/api/wecom/calendar/events", map[string]any{
			"title": "超长日程", "start_time": "2026-01-01T09:00:00Z", "end_time": "2026-01-01T10:00:00Z", "organizer_id": emp})
		want(t, r, 201)
		return r.Map(t)
	}())
	asset := func() int {
		return env.QueryInt(t, `INSERT INTO assets (asset_no, name, asset_type, status) VALUES ('OVL-'||nextval('assets_id_seq'), '超长资产', 'laptop', 'in_stock') RETURNING id`)
	}
	assignedAsset := func() int {
		id := asset()
		env.Exec(t, `UPDATE assets SET status='assigned', assigned_to=$2 WHERE id=$1`, id, emp)
		return id
	}
	newEmployee := func() int { return env.Employee(t, "超长离职", dept) }
	newAssignment := func() int {
		e := env.Employee(t, "超长分配", dept)
		return env.Assignment(t, e, project, 100, "2024-01-01", "")
	}
	newCandidate := func() int { return env.Candidate(t, "超长候选", job, "") }
	feedbackSeq := 0
	interview := env.QueryInt(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, recorded_by_user_id)
		VALUES ($1, now(), '面试官', 'ovl-user') RETURNING id`, cand)
	// asg is emp's own assignment: the tracking notes and the update below all name emp and this project
	asg := env.Assignment(t, emp, project, 100, "2024-01-01", "")
	trackNote := idOf(func() map[string]any {
		r := env.Do(t, testutil.Admin, "POST", "/api/allocations/tracking-notes", map[string]any{
			"employee_id": emp, "project_id": project, "assignment_id": asg, "category": "general", "content": "初始跟进"})
		want(t, r, 201)
		return r.Map(t)
	}())
	clientCert := idOf(func() map[string]any {
		r := env.Do(t, testutil.Admin, "POST", "/api/client-certifications", map[string]any{
			"employee_id": emp, "client_id": client, "level": "L1", "certified_at": "2024-01-01"})
		want(t, r, 201)
		return r.Map(t)
	}())

	return []writeCase{
		// organization
		{route: "POST /api/departments", path: fixed("/api/departments"), ok: 201,
			body: map[string]any{"name": "部门#N#", "department_leader": "负责人"}},
		{route: "PUT /api/departments/:id", path: fixed("/api/departments/" + itoa(dept)), ok: 200,
			body: map[string]any{"name": "部门#N#", "department_leader": "负责人"}},
		{route: "POST /api/departments/import", path: fixed("/api/departments/import"), ok: 200,
			body: map[string]any{"rows": []any{map[string]any{"name": "导入部门#N#", "parent_path": "超长导入上级"}}}},
		// recruitment
		{route: "POST /api/project-teams", path: fixed("/api/project-teams"), ok: 201,
			body: map[string]any{"name": "团队#N#", "description": "说明", "stability_template": []any{"问题"}}},
		{route: "PUT /api/project-teams/:id", path: fixed("/api/project-teams/" + itoa(team)), ok: 200,
			body: map[string]any{"name": "团队#N#", "description": "说明", "stability_template": []any{"问题"}}},
		{route: "POST /api/jobs", path: fixed("/api/jobs"), ok: 201,
			body: map[string]any{"title": "岗位#N#", "department": "研发", "base_location": "上海", "job_description": "描述", "status": "招聘中", "project_team_id": team}},
		{route: "PUT /api/jobs/:id", path: fixed("/api/jobs/" + itoa(job)), ok: 200,
			body: map[string]any{"title": "岗位#N#", "department": "研发", "base_location": "上海", "job_description": "描述", "status": "招聘中"}},
		{route: "POST /api/candidates", path: fixed("/api/candidates"), ok: 201,
			body: map[string]any{"name": "候选人#N#", "phone": "1380000#N#", "email": "c#N#@example.com", "base_city": "上海",
				"resume_text": "简历", "expected_salary": "20k", "source": "BOSS直聘", "stability_assessment": "稳定", "job_id": job}},
		{route: "PUT /api/candidates/:id", path: fixed("/api/candidates/" + itoa(cand)), ok: 200,
			body: map[string]any{"name": "候选人#N#", "phone": "1880000#N#", "email": "u#N#@example.com", "base_city": "上海",
				"expected_salary": "20k", "source": "BOSS直聘", "stability_assessment": "稳定"}},
		{route: "POST /api/candidates/:id/status", path: func() string { return cpath(newCandidate(), "/status") }, ok: 200,
			body: map[string]any{"status": "淘汰", "reason": "能力不匹配", "note": "备注"}},
		{route: "POST /api/candidates/:id/to-pool", path: func() string { return cpath(newCandidate(), "/to-pool") }, ok: 200,
			body: map[string]any{"reason": "暂无岗位", "direction": "后端", "tags": []any{"Go"}, "note": "备注"}},
		{route: "POST /api/candidates/:id/recommend", path: func() string {
			id := newCandidate()
			env.Exec(t, `UPDATE candidates SET current_status='淘汰', rejection_reason='能力不匹配' WHERE id=$1`, id)
			return cpath(id, "/recommend")
		}, ok: 200,
			body: map[string]any{"note": "推荐", "job_id": job2}},
		{route: "POST /api/candidates/:id/timeline", path: fixed(cpath(cand, "/timeline")), ok: 201,
			body: map[string]any{"content": "跟进"}},
		{route: "PUT /api/recruit/settings/:key", path: fixed("/api/recruit/settings/ai_clean_model"), ok: 200,
			body: map[string]any{"value": "deepseek-chat"}},
		// M3 interviews
		{route: "POST /api/candidates/:id/interviews", path: func() string { return cpath(newCandidate(), "/interviews") }, ok: 201,
			body: map[string]any{"appointment_time": "2026-06-01T10:00:00+08:00", "interviewer_name": "面试官", "interviewer_user_id": "ovl-user",
				"result": "通过", "technical_feedback": "反馈", "meeting_link": "https://meet.example.com/x", "meeting_platform": "腾讯会议", "advance_to": "keep"}},
		{route: "PUT /api/candidates/:id/interviews/:iid", path: fixed(cpath(cand, "/interviews/"+itoa(interview))), ok: 200,
			body: map[string]any{"appointment_time": "2026-06-01T10:00:00+08:00", "interviewer_name": "面试官", "interviewer_user_id": "ovl-user",
				"result": "通过", "technical_feedback": "反馈", "meeting_link": "https://meet.example.com/x", "meeting_platform": "腾讯会议", "advance_to": "keep"}},
		{route: "POST /api/interviews/parse-link", path: fixed("/api/interviews/parse-link"), ok: 200,
			body: map[string]any{"text": "5月1日 10:00"}},
		// candidate to employee: a fresh candidate waiting to onboard for every request, since a record is made once
		{route: "POST /api/candidates/:id/create-employee", path: func() string { return cpath(hireCandidate(t, env, "超长建档"), "/create-employee") }, ok: 201,
			body: map[string]any{"name": "建档员工#N#", "english_name": "Hire", "email": "h#N#@example.com", "phone": "1370000#N#", "position": "后端", "base_city": "上海",
				"company_id": env.DefaultCompanyID(t)}},
		{route: "POST /api/interview-feedback/:token", path: func() string {
			feedbackSeq++
			token := fmt.Sprintf("%043d", feedbackSeq) // a well-formed token, one per request (a link answers once)
			env.Exec(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, recorded_by_user_id, feedback_token, feedback_token_expiry)
				VALUES ($1, now(), '面试官', 'ovl-user', $2, now() + interval '1 day')`, cand, token)
			return "/api/interview-feedback/" + token
		}, ok: 200,
			body: map[string]any{"technical_rating": 3, "communication_rating": 4, "learning_rating": 5, "overall_recommendation": "通过",
				"technical_feedback": "技术扎实，沟通顺畅，学习能力强。"}},
		// assets
		{route: "POST /api/assets/categories", path: fixed("/api/assets/categories"), ok: 201, body: map[string]any{"name": "test-类别#N#"}},
		{route: "PUT /api/assets/categories/:cid", path: fixed("/api/assets/categories/" + itoa(category)), ok: 200, body: map[string]any{"name": "test-类别#N#"}},
		{route: "POST /api/assets/categories/import", path: fixed("/api/assets/categories/import"), ok: 200,
			body: map[string]any{"rows": []any{map[string]any{"name": "test-导入类别#N#"}}}},
		{route: "POST /api/assets/import", path: fixed("/api/assets/import"), ok: 200, body: map[string]any{
			"rows": []any{map[string]any{
				"asset_no": "IMP#N#", "name": "导入电脑", "serial_number": "SN#N#", "asset_type": "laptop",
				"category_name": "", "brand": "品牌", "model": "型号", "purchase_date": "2024-01-01",
				"purchase_price": 100, "warranty_expiry": "2027-01-01", "unit": "台", "department_name": "",
				"manager_employee_no": "", "purchase_channel": "京东", "workplace_name": "超长职场", "notes": "备注"}}}},
		{route: "POST /api/assets", path: fixed("/api/assets"), ok: 201, body: map[string]any{
			"asset_no": "A#N#", "name": "电脑", "serial_number": "SN#N#", "asset_type": "laptop", "brand": "品牌", "model": "型号",
			"purchase_date": "2024-01-01", "warranty_expiry": "2027-01-01", "notes": "备注", "unit": "台", "purchase_channel": "京东",
			"workplace_id": workplace, "category_id": category}},
		{route: "PUT /api/assets/:id", path: func() string { return "/api/assets/" + itoa(asset()) }, ok: 200, body: map[string]any{
			"asset_no": "B#N#", "name": "电脑", "serial_number": "SN#N#", "asset_type": "laptop", "brand": "品牌", "model": "型号",
			"purchase_date": "2024-01-01", "warranty_expiry": "2027-01-01", "notes": "备注", "unit": "台", "purchase_channel": "京东",
			"workplace_id": workplace}},
		{route: "POST /api/assets/:id/assign", path: func() string { return "/api/assets/" + itoa(asset()) + "/assign" }, ok: 200,
			body: map[string]any{"employee_id": emp, "note": "领用", "assign_type": "assign", "borrow_due_date": ""}},
		{route: "POST /api/assets/:id/unassign", path: func() string { return "/api/assets/" + itoa(assignedAsset()) + "/unassign" }, ok: 200,
			body: map[string]any{"note": "归还"}},
		{route: "POST /api/assets/:id/repair-start", path: func() string { return "/api/assets/" + itoa(asset()) + "/repair-start" }, ok: 200,
			body: map[string]any{"note": "送修"}},
		{route: "POST /api/assets/:id/repair-end", path: func() string {
			id := asset()
			env.Exec(t, `UPDATE assets SET status='under_repair' WHERE id=$1`, id)
			return "/api/assets/" + itoa(id) + "/repair-end"
		}, ok: 200, body: map[string]any{"note": "修好"}},
		{route: "POST /api/assets/:id/outbound", path: func() string { return "/api/assets/" + itoa(asset()) + "/outbound" }, ok: 200,
			body: map[string]any{"note": "出库", "outbound_reason": "retired"}},
		// users and roles
		{route: "POST /api/users", path: fixed("/api/users"), ok: 201, body: map[string]any{
			"name": "用户#N#", "avatar": "https://example.com/a.png", "username": "user#N#"}},
		{route: "PUT /api/users/:id", path: fixed("/api/users/ovl-user"), ok: 200, body: map[string]any{
			"name": "用户#N#", "avatar": "https://example.com/a.png", "status": "active"}},
		{route: "POST /api/roles", path: fixed("/api/roles"), ok: 201, body: map[string]any{
			"code": "test_ovl_#N#", "name": "角色#N#", "description": "说明", "menu_codes": []any{"menu:employees"}, "data_scope": "all", "recruit_data_scope": "all"}},
		{route: "PUT /api/roles/:id", path: fixed("/api/roles/" + itoa(role)), ok: 200, body: map[string]any{
			"name": "角色#N#", "description": "说明", "menu_codes": []any{"menu:employees"}, "data_scope": "all", "recruit_data_scope": "all"}},
		{route: "PUT /api/roles/:id/permissions", path: fixed("/api/roles/" + itoa(role) + "/permissions"), ok: 204,
			body: map[string]any{"permission_codes": []any{"employee:view"}}},
		// WeCom calendar (a local store)
		{route: "POST /api/wecom/calendar/events", path: fixed("/api/wecom/calendar/events"), ok: 201, body: map[string]any{
			"title": "日程", "description": "说明", "start_time": "2026-01-01T09:00:00Z", "end_time": "2026-01-01T10:00:00Z",
			"location": "会议室", "organizer_id": emp}},
		{route: "PUT /api/wecom/calendar/events/:id", path: fixed("/api/wecom/calendar/events/" + itoa(event)), ok: 200, body: map[string]any{
			"title": "日程", "description": "说明", "start_time": "2026-01-01T09:00:00Z", "end_time": "2026-01-01T10:00:00Z",
			"location": "会议室"}},
		// admin
		{route: "POST /api/admin/import", path: fixed("/api/admin/import"), ok: 200,
			body: map[string]any{"data": map[string]any{"position_configs": []any{map[string]any{"name": "test-导入职位#N#", "category": "tech"}}}}},
		// workplaces, companies, cities, positions, tech stacks
		{route: "POST /api/workplaces", path: fixed("/api/workplaces"), ok: 201,
			body: map[string]any{"company_id": cid, "name": "职场#N#", "type": "own", "address": "地址"}},
		{route: "PUT /api/workplaces/:id", path: fixed("/api/workplaces/" + itoa(workplace)), ok: 200,
			body: map[string]any{"name": "职场#N#", "type": "own", "address": "地址", "is_active": true}},
		{route: "POST /api/companies", path: fixed("/api/companies"), ok: 201,
			body: map[string]any{"name": "公司#N#", "employee_no_prefix": "C", "employee_no_width": 4, "employee_no_next": 1}},
		{route: "PUT /api/companies/:id", path: fixed("/api/companies/" + itoa(otherCompany)), ok: 200,
			body: map[string]any{"name": "公司#N#", "employee_no_prefix": "W", "employee_no_width": 4, "employee_no_next": 1}},
		{route: "POST /api/base-cities", path: fixed("/api/base-cities"), ok: 201, body: map[string]any{"name": "城市#N#"}},
		// the level rates: append-only, so the body as it is adds the one row the over-long ones are compared with
		{route: "POST /api/settlement/rates", path: fixed("/api/settlement/rates"), ok: 201,
			body: map[string]any{"base_level": "mid", "monthly_rate": 1000, "valid_from": "2026-01-01"}},
		{route: "PUT /api/base-cities/:id", path: fixed("/api/base-cities/" + itoa(city)), ok: 200, body: map[string]any{"name": "城市#N#", "is_active": true}},
		{route: "POST /api/position-configs", path: fixed("/api/position-configs"), ok: 201, body: map[string]any{"name": "test-职位#N#", "category": "tech"}},
		{route: "PUT /api/position-configs/:id", path: fixed("/api/position-configs/" + itoa(position)), ok: 200, body: map[string]any{"name": "test-职位#N#", "category": "tech"}},
		{route: "POST /api/position-configs/import", path: fixed("/api/position-configs/import"), ok: 200,
			body: map[string]any{"rows": []any{map[string]any{"name": "test-导入职位#N#", "category": "tech"}}}},
		{route: "POST /api/tech-stack-configs", path: fixed("/api/tech-stack-configs"), ok: 201, body: map[string]any{"name": "test-技术#N#"}},
		{route: "PUT /api/tech-stack-configs/:id", path: fixed("/api/tech-stack-configs/" + itoa(tech)), ok: 200, body: map[string]any{"name": "test-技术#N#"}},
		{route: "POST /api/tech-stack-configs/import", path: fixed("/api/tech-stack-configs/import"), ok: 200,
			body: map[string]any{"rows": []any{map[string]any{"name": "test-导入技术#N#"}}}},
		// clients and projects
		{route: "POST /api/clients", path: fixed("/api/clients"), ok: 201, body: map[string]any{
			"name": "客户#N#", "short_name": "简称#N#", "industry": "金融", "contact_person": "联系人", "contact_email": "c@example.com",
			"contact_phone": "13800000000", "address": "地址", "notes": "备注"}},
		{route: "PUT /api/clients/:id", path: fixed("/api/clients/" + itoa(client)), ok: 200, body: map[string]any{
			"name": "客户#N#", "short_name": "简称#N#", "industry": "金融", "contact_person": "联系人", "contact_email": "c@example.com",
			"contact_phone": "13800000000", "address": "地址", "notes": "备注", "status": "active"}},
		{route: "POST /api/clients/import", path: fixed("/api/clients/import"), ok: 200, body: map[string]any{"rows": []any{map[string]any{
			"name": "导入客户#N#", "short_name": "简称", "industry": "金融", "contact_person": "联系人", "contact_email": "c@example.com",
			"contact_phone": "13800000000", "address": "地址", "notes": "备注"}}}},
		{route: "POST /api/projects", path: fixed("/api/projects"), ok: 201, body: map[string]any{
			"client_id": client, "name": "项目#N#", "code": "P#N#", "description": "说明", "phase": "实施", "bu_id": env.BU(t), "start_date": "2024-01-01",
			"end_date": "", "estimated_end_date": "2026-12-31", "billing_type": "time_materials", "billing_frequency": "monthly",
			"notes": "备注", "client_owner_name": "客户负责人", "client_owner_phone": "13800000000"}},
		{route: "PUT /api/projects/:id", path: fixed("/api/projects/" + itoa(project2)), ok: 200, body: map[string]any{
			"name": "项目#N#", "code": "Q#N#", "description": "说明", "phase": "实施", "start_date": "2024-01-01",
			"end_date": "", "estimated_end_date": "2026-12-31", "billing_type": "time_materials", "billing_frequency": "monthly",
			"notes": "备注", "client_owner_name": "客户负责人", "client_owner_phone": "13800000000"}},
		{route: "POST /api/projects/import", path: fixed("/api/projects/import"), ok: 200, body: map[string]any{"rows": []any{map[string]any{
			"client_name": "超长导入客户", "name": "导入项目#N#", "code": "I#N#", "description": "说明", "phase": "实施", "owner_employee_no": "",
			"bu_name": "T-BU",
			"start_date": "2024-01-01", "end_date": "", "estimated_end_date": "", "billing_type": "", "billing_frequency": "", "notes": "备注"}}}},
		{route: "PUT /api/projects/:id/status", path: func() string { return "/api/projects/" + itoa(env.Project(t, client, "状态项目", "")) + "/status" }, ok: 204,
			body: map[string]any{"status": "completed", "reason": "结项"}},
		{route: "POST /api/projects/:id/attachments", path: fixed("/api/projects/" + itoa(project) + "/attachments"), ok: 201,
			body: map[string]any{"name": "附件", "file_type": "pdf", "file_path": "/files/a.pdf", "description": "说明"}},
		// allocation and its change log
		{route: "POST /api/allocations/changes/remarks", path: fixed("/api/allocations/changes/remarks"), ok: 201,
			body: map[string]any{"employee_id": emp, "remark": "备注"}},
		{route: "POST /api/allocations/assignments", path: fixed("/api/allocations/assignments"), ok: 201, body: map[string]any{
			"project_id": project, "role": "开发", "join_date": "2024-01-01", "planned_leave": "", "allocation_pct": 100, "notes": "备注"},
			extra: func() map[string]any { return map[string]any{"employee_id": env.Employee(t, "超长加入", dept)} }},
		{route: "PUT /api/allocations/assignments/:id", path: fixed("/api/allocations/assignments/" + itoa(asg)), ok: 200, body: map[string]any{
			"role": "开发", "planned_leave": "", "project_level": "", "external_employee_no": "", "business_domain": "",
			"client_contact": "", "mentor_name": "", "cert_status": "", "planned_cert_date": "", "settlement_entity": "", "notes": "备注"}},
		{route: "POST /api/allocations/tracking-notes", path: fixed("/api/allocations/tracking-notes"), ok: 201, body: map[string]any{
			"employee_id": emp, "project_id": project, "assignment_id": asg, "category": "general", "event_date": "2026-01-01", "content": "跟进内容"}},
		{route: "PUT /api/allocations/tracking-notes/:id", path: fixed("/api/allocations/tracking-notes/" + itoa(trackNote)), ok: 200, body: map[string]any{
			"category": "cert", "event_date": "2026-01-02", "content": "更新跟进"}},
		{route: "POST /api/allocations/assignments/:id/withdraw", path: func() string { return "/api/allocations/assignments/" + itoa(newAssignment()) + "/withdraw" }, ok: 200,
			body: map[string]any{"reason": "录错了"}},
		{route: "POST /api/allocations/assignments/:id/leave", path: func() string { return "/api/allocations/assignments/" + itoa(newAssignment()) + "/leave" }, ok: 200,
			body: map[string]any{"leave_date": "2024-06-30", "reason": "结束"}},
		{route: "POST /api/allocations/assignments/:id/transfer", path: func() string { return "/api/allocations/assignments/" + itoa(newAssignment()) + "/transfer" }, ok: 200,
			body: map[string]any{"target_project_id": project2, "effective_date": "2024-07-01", "role": "开发", "planned_leave": "", "notes": "备注"}},
		{route: "POST /api/allocations/adjustments", path: fixed("/api/allocations/adjustments"), ok: 201,
			body: map[string]any{"assignment_id": asg, "month": "2024-03-01", "adjusted_pct": 50, "reason": "调整"}},
		{route: "POST /api/certifications", path: fixed("/api/certifications"), ok: 201,
			body:  map[string]any{"project_id": project, "level": "L1", "certified_at": "2024-01-01", "notes": "备注"},
			extra: func() map[string]any { return map[string]any{"employee_id": env.Employee(t, "超长认证", dept)} }},
		{route: "POST /api/client-certifications", path: fixed("/api/client-certifications"), ok: 201,
			body:  map[string]any{"client_id": client, "level": "L1", "certified_at": "2024-01-01", "notes": "备注"},
			extra: func() map[string]any { return map[string]any{"employee_id": env.Employee(t, "超长认证", dept)} }},
		{route: "PUT /api/client-certifications/:id", path: fixed("/api/client-certifications/" + itoa(clientCert)), ok: 200,
			body: map[string]any{"level": "L2", "certified_at": "2024-02-01", "notes": "备注"}},
		// employees
		{route: "POST /api/employees", path: fixed("/api/employees"), ok: 201, body: employeeBody(cid, workplace)},
		{route: "PUT /api/employees/:id", path: fixed("/api/employees/" + itoa(emp)), ok: 200, body: func() map[string]any {
			b := employeeBody(cid, workplace)
			delete(b, "employee_no")
			delete(b, "wecom_userid")
			b["effective_date"] = "2024-01-01"
			return b
		}()},
		{route: "POST /api/employees/:id/resign", path: func() string { return "/api/employees/" + itoa(newEmployee()) + "/resign" }, ok: 200,
			body: map[string]any{"resign_date": "2026-01-31", "reason": "个人原因"}},
		{route: "POST /api/employees/:id/salary-records", path: fixed("/api/employees/" + itoa(emp) + "/salary-records"), ok: 201,
			body: map[string]any{"salary": 10000, "salary_frequency": "monthly", "effective_date": "2024-01-01", "reason": "备注"}},
		{route: "POST /api/employees/:id/discipline-records", path: fixed("/api/employees/" + itoa(emp) + "/discipline-records"), ok: 201,
			body: map[string]any{"kind": "penalty", "category": "warning", "occurred_on": "2024-01-01", "reason": "事由"}},
		{route: "POST /api/employees/import", path: fixed("/api/employees/import"), ok: 200, body: map[string]any{"rows": []any{map[string]any{
			"name": "导入员工", "employee_no": "IMP#N#", "wecom_userid": "", "gender": "male", "email": "i@example.com", "phone": "13800000000",
			"telephone": "021-1234", "alias": "别名", "position": "开发", "base_level": "", "hire_date": "2024-01-01", "base_city": "上海",
			"workplace": "超长导入职场"}}}},
		// invoices
		{route: "POST /api/invoice-sellers", path: fixed("/api/invoice-sellers"), ok: 201, body: overlongSellerBody()},
		{route: "PUT /api/invoice-sellers/:id", path: fixed("/api/invoice-sellers/" + itoa(seller)), ok: 200, body: overlongSellerBody()},
		{route: "POST /api/invoice-parties", path: fixed("/api/invoice-parties"), ok: 201, body: map[string]any{"name": "客户方#N#", "address": "地址", "note": "备注"}},
		{route: "PUT /api/invoice-parties/:id", path: fixed("/api/invoice-parties/" + itoa(party)), ok: 200, body: map[string]any{"name": "客户方#N#", "address": "地址", "note": "备注"}},
		{route: "POST /api/invoices", path: fixed("/api/invoices"), ok: 201, body: map[string]any{
			"seller_id": seller, "invoice_date": "2026-01-15", "invoice_suffix": "", "currency": "USD",
			"bill_to": map[string]any{"name": "Buyer", "address": "Addr"}, "ship_to": map[string]any{"name": "Ship", "address": "Addr"},
			"comments": "c", "salesperson": "s", "po_number": "po", "ship_date": "", "ship_via": "air", "fob_point": "f", "terms": "t",
			"items": []any{map[string]any{"quantity": 1, "description": "Service", "unit_price": 100}}}},
		{route: "POST /api/invoices/:id/void", path: func() string {
			r := env.Do(t, testutil.Admin, "POST", "/api/invoices", map[string]any{"seller_id": seller, "invoice_date": "2026-01-15",
				"bill_to": map[string]any{"name": "Buyer", "address": "Addr"}, "items": []any{map[string]any{"quantity": 1, "description": "S", "unit_price": 1}}})
			want(t, r, 201)
			return "/api/invoices/" + itoa(idOf(r.Map(t))) + "/void"
		}, ok: 200, body: map[string]any{"reason": "作废"}},
		// reports
		{route: "POST /api/reports/export", path: fixed("/api/reports/export"), ok: 200,
			body: map[string]any{"report_type": "employee_allocation", "format": "csv", "filters": map[string]any{"start_month": "2024-01", "end_month": "2024-02"}}},
	}
}

func employeeBody(companyID, workplaceID int) map[string]any {
	return map[string]any{
		"name": "员工#N#", "employee_no": "OVL#N#", "wecom_userid": "wx#N#", "email": "e#N#@example.com", "phone": "13800000000",
		"telephone": "021-1234", "avatar": "https://example.com/a.png", "thumb_avatar": "https://example.com/t.png",
		"qrcode": "https://example.com/q.png", "gender": "male", "english_name": "Tom", "alias": "别名", "position": "开发",
		"external_position": "工程师", "base_level": "", "tech_stack": []any{"Go"}, "hire_date": "2024-01-01", "birth_date": "1990-01-01",
		"identity_number": "110101199001011234", "address": "地址", "emergency_contact": "联系人", "emergency_phone": "13900000000",
		"base_city": "上海", "company_id": companyID, "workplace_id": workplaceID,
	}
}

func overlongSellerBody() map[string]any {
	return map[string]any{
		"name": "卖方#N#", "address": "地址", "phone": "021", "fax": "022", "vat_number": "VAT", "bank_name": "银行",
		"bank_address": "银行地址", "bank_account": "6222", "account_name": "户名", "swift_code": "SWIFT", "invoice_suffix": "",
		"is_default": true,
	}
}
