//go:build integration

package apitest

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Fixtures and readers of the recruitment report tests. Candidates, interviews, offers and time-line events are
// written straight into the tables (never through the API under test) with the times the test chooses; the one
// test that goes through the real process (recruit_report_process_test.go) says so.

// The people of the report tests, created by reportUsers. They are roles of their own, so that the seeded ones
// (and their other tests) keep meaning what they meant.
var (
	repAll    = testutil.User("t-rep-all")    // recruit:view + recruit:report, scope all
	repOwnA   = testutil.User("t-rep-own-a")  // the same, scope own
	repOwnB   = testutil.User("t-rep-own-b")  // the same, scope own, another person
	repDept1  = testutil.User("t-rep-dept1")  // the same, scope department (employee in the department)
	repDept2  = testutil.User("t-rep-dept2")  // another person of the same department
	repHR     = testutil.User("t-rep-hr")     // recruit:view + recruit:edit + recruit:report + recruit:report-hr, scope all
	repNoView = testutil.User("t-rep-noview") // recruit:report only (no recruit:view), scope all
	repNoRep  = testutil.User("t-rep-norep")  // recruit:view only, scope all (t-rec-view is the seeded twin)
	repHRDept = testutil.User("t-rep-hrdept") // report + report-hr + edit, scope department (employee in the department)
	repHRMate = testutil.User("t-rep-hrmate") // the same department, scope own, may edit
	repHROwn  = testutil.User("t-rep-hrown")  // report + report-hr + edit, scope own (no department)
)

// reportRoles makes the roles and users of the report tests (idempotent; the users are wiped by every reset, the
// roles are not) and returns the department the two department users belong to.
func reportRoles(t *testing.T, env *testutil.Env) (deptID int) {
	t.Helper()
	roles := []struct {
		code, scope string
		perms       []string
	}{
		{"t_rep_all", "all", []string{"recruit:view", "recruit:report"}},
		{"t_rep_own", "own", []string{"recruit:view", "recruit:report"}},
		{"t_rep_dept", "department", []string{"recruit:view", "recruit:report"}},
		{"t_rep_hr", "all", []string{"recruit:view", "recruit:edit", "recruit:report", "recruit:report-hr"}},
		{"t_rep_noview", "all", []string{"recruit:report"}},
		{"t_rep_norep", "all", []string{"recruit:view"}},
		{"t_rep_hr_dept", "department", []string{"recruit:view", "recruit:edit", "recruit:report", "recruit:report-hr"}},
		{"t_rep_hr_own", "own", []string{"recruit:view", "recruit:edit", "recruit:report", "recruit:report-hr"}},
	}
	for _, r := range roles {
		env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
			VALUES ($1, $1, '', false, 'all', $2) ON CONFLICT (code) DO UPDATE SET recruit_data_scope = EXCLUDED.recruit_data_scope`, r.code, r.scope)
		env.Exec(t, `DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE code = $1)`, r.code)
		for _, p := range r.perms {
			env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = $1 AND p.code = $2`, r.code, p)
		}
	}
	deptID = env.Department(t, "Rep-Dept", 0)
	e1, e2 := env.Employee(t, "Dept One", deptID), env.Employee(t, "Dept Two", deptID)
	env.CreateUser(t, "t-rep-all", 0, "t_rep_all")
	env.CreateUser(t, "t-rep-own-a", 0, "t_rep_own")
	env.CreateUser(t, "t-rep-own-b", 0, "t_rep_own")
	env.CreateUser(t, "t-rep-dept1", e1, "t_rep_dept")
	env.CreateUser(t, "t-rep-dept2", e2, "t_rep_dept")
	env.CreateUser(t, "t-rep-hr", 0, "t_rep_hr")
	env.CreateUser(t, "t-rep-noview", 0, "t_rep_noview")
	env.CreateUser(t, "t-rep-norep", 0, "t_rep_norep")
	env.CreateUser(t, "t-rep-hrdept", e1, "t_rep_hr_dept")
	env.CreateUser(t, "t-rep-hrmate", e2, "t_rep_hr_own")
	env.CreateUser(t, "t-rep-hrown", 0, "t_rep_hr_own")
	return deptID
}

// cst is a Beijing wall-clock time.
func cst(y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, time.FixedZone("CST", 8*3600))
}

// candSpec describes a candidate of a report test.
type candSpec struct {
	Name     string
	Job      int       // 0 = no vacancy
	By       string    // created_by_user_id ("" = nobody)
	Status   string    // default 待审
	Created  time.Time // default: now
	Updated  time.Time // default: Created
	Pool     bool      // in the talent pool (then no vacancy, status 待审)
	Deleted  bool      // in the recycle bin
	Source   string
	Salary   string
	Years    *int
	Rejected string // rejection reason when Status is 淘汰
	RejectAt time.Time
}

var repSeq int

// repCand inserts the candidate and returns its id.
func repCand(t *testing.T, env *testutil.Env, c candSpec) int {
	t.Helper()
	repSeq++
	if c.Name == "" {
		c.Name = fmt.Sprintf("Cand%d", repSeq)
	}
	if c.Status == "" {
		c.Status = "待审"
	}
	if c.Created.IsZero() {
		c.Created = time.Now()
	}
	if c.Updated.IsZero() {
		c.Updated = c.Created
	}
	var job, by, reason, rejAt, reserved, deleted any
	if c.Job > 0 && !c.Pool {
		job = c.Job
	}
	if c.By != "" {
		by = c.By
	}
	if c.Status == "淘汰" {
		reason = "技能不匹配"
		if c.Rejected != "" {
			reason = c.Rejected
		}
		rejAt = c.Created
		if !c.RejectAt.IsZero() {
			rejAt = c.RejectAt
		}
	}
	scope := "pipeline"
	if c.Pool {
		scope, reserved = "pool", c.Created
	}
	if c.Deleted {
		deleted = c.Updated
	}
	return env.QueryInt(t, `
		INSERT INTO candidates (name, phone, job_id, created_by_user_id, resume_text, current_status, candidate_scope, reserved_at,
		                        source, expected_salary, years_of_experience, rejection_reason, rejected_at, created_at, updated_at, deleted_at)
		VALUES ($1::varchar, $2, $3, $4, 'resume of '||$1::varchar, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15) RETURNING id`,
		c.Name, fmt.Sprintf("137%08d", repSeq), job, by, c.Status, scope, reserved, c.Source, c.Salary, c.Years, reason, rejAt, c.Created, c.Updated, deleted)
}

// repEvent inserts a time-line event of the candidate at the given time.
func repEvent(t *testing.T, env *testutil.Env, candID int, typ, from, to string, at time.Time, operator string) {
	t.Helper()
	var f, tv, op any
	if from != "" {
		f = from
	}
	if to != "" {
		tv = to
	}
	if operator != "" {
		op = operator
	}
	env.Exec(t, `INSERT INTO candidate_timeline_events (candidate_id, event_type, from_value, to_value, operator_user_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, candID, typ, f, tv, op, at)
}

// repMoved records a 状态变更 event.
func repMoved(t *testing.T, env *testutil.Env, candID int, from, to string, at time.Time) {
	t.Helper()
	repEvent(t, env, candID, "状态变更", from, to, at, "t-rep-hr")
}

// ivSpec describes an interview.
type ivSpec struct {
	Round       int // default 1
	At          time.Time
	Result      string // default 待面试
	Interviewer string // default "Interviewer"
	By          string // recorded_by_user_id, default t-rep-hr
	Created     time.Time
	Job         int
}

// repInterview inserts the interview and returns its id.
func repInterview(t *testing.T, env *testutil.Env, candID int, x ivSpec) int {
	t.Helper()
	if x.Round == 0 {
		x.Round = 1
	}
	if x.Result == "" {
		x.Result = "待面试"
	}
	if x.Interviewer == "" {
		x.Interviewer = "Interviewer"
	}
	if x.By == "" {
		x.By = "t-rep-hr"
	}
	if x.Created.IsZero() {
		x.Created = x.At
	}
	var job any
	if x.Job > 0 {
		job = x.Job
	}
	return env.QueryInt(t, `INSERT INTO interviews (candidate_id, round_number, appointment_time, interviewer_name, result, job_id, recorded_by_user_id, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8) RETURNING id`, candID, x.Round, x.At, x.Interviewer, x.Result, job, x.By, x.Created)
}

// offerSpec describes an offer.
type offerSpec struct {
	Status    string // default 已发出
	Decided   time.Time
	Updated   time.Time // default: Decided, else now
	Reason    string
	OnboardOn string // YYYY-MM-DD
	By        string
}

// repOffer inserts the offer straight into the table (an accepted one without a decision time is what HR marking it
// leaves) and returns its id.
func repOffer(t *testing.T, env *testutil.Env, candID int, x offerSpec) int {
	t.Helper()
	if x.Status == "" {
		x.Status = "已发出"
	}
	if x.By == "" {
		x.By = "t-rep-hr"
	}
	if x.Updated.IsZero() {
		x.Updated = x.Decided
	}
	if x.Updated.IsZero() {
		x.Updated = time.Now()
	}
	snapshot := "NULL"
	if x.Status != "草稿" && x.Status != "已撤回" {
		snapshot = `'{"display_name":"我司","hr_phone":"","legal_name":"我司"}'::jsonb`
	}
	var decided, reason, onboard any
	if !x.Decided.IsZero() {
		decided = x.Decided
	}
	if x.Reason != "" {
		reason = x.Reason
	}
	if x.OnboardOn != "" {
		onboard = x.OnboardOn
	}
	return env.QueryInt(t, `INSERT INTO offers (candidate_id, status, company_id, company_snapshot, created_by_user_id, candidate_decided_at, rejection_reason, onboard_date, created_at, updated_at)
		VALUES ($1, $2, $3, `+snapshot+`, $4, $5, $6, $7, $8, $8) RETURNING id`, candID, x.Status, env.DefaultCompanyID(t), x.By, decided, reason, onboard, x.Updated)
}

// ---------------------------------------------------------------- reading the answers

// repGet GETs a report as who and returns the decoded data (the test fails unless it is a 200).
func repGet(t *testing.T, env *testutil.Env, who testutil.Identity, path string) map[string]any {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/reports/recruitment"+path, nil)
	want(t, r, 200)
	return r.Map(t)
}

// repInto GETs a report as who and decodes it into out.
func repInto(t *testing.T, env *testutil.Env, who testutil.Identity, path string, out any) {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/reports/recruitment"+path, nil)
	want(t, r, 200)
	r.Decode(t, out)
}

// num reads a number of a decoded object by a dotted path ("kpi.open_jobs"); it fails the test when it is not one.
func num(t *testing.T, v any, path string) float64 {
	t.Helper()
	got := dig(t, v, path)
	f, ok := got.(float64)
	if !ok {
		t.Fatalf("%s is %v (%T), not a number", path, got, got)
	}
	return f
}

// dig follows a dotted path through objects (numbers index into lists).
func dig(t *testing.T, v any, path string) any {
	t.Helper()
	cur := v
	for _, part := range splitPath(path) {
		switch x := cur.(type) {
		case map[string]any:
			next, ok := x[part]
			if !ok {
				t.Fatalf("no %q in %s (have %v)", part, path, mapKeys(x))
			}
			cur = next
		case []any:
			var i int
			if _, err := fmt.Sscanf(part, "%d", &i); err != nil || i < 0 || i >= len(x) {
				t.Fatalf("%q does not index a list of %d in %s", part, len(x), path)
			}
			cur = x[i]
		default:
			t.Fatalf("cannot follow %q in %s: %v is %T", part, path, cur, cur)
		}
	}
	return cur
}

func splitPath(p string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == '.' {
			out = append(out, p[start:i])
			start = i + 1
		}
	}
	return out
}

func mapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// funnelCounts reads the four counts of a funnel answer.
func funnelCounts(t *testing.T, v any, path string) [4]int {
	t.Helper()
	var out [4]int
	for i := range out {
		out[i] = int(num(t, v, fmt.Sprintf("%s.%d.count", path, i)))
	}
	return out
}

// jsonOf is a compact rendering of a decoded value, for failure messages.
func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// mustCST reads "2006-01-02 15:04" as Beijing wall-clock time.
func mustCST(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02 15:04", s, time.FixedZone("CST", 8*3600))
	if err != nil {
		t.Fatal(err)
	}
	return tm
}
