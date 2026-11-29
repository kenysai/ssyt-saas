//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestRecruitTeamCRUD(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "客户")
	proj := env.Project(t, client, "项目一", "P1")

	r := env.Do(t, full, "POST", "/api/project-teams", map[string]any{
		"name": "  平台组  ", "description": " 说明 ", "stability_template": []string{" 为什么离职？ ", "", "  ", "期望？"}, "project_id": proj,
	})
	want(t, r, 201)
	tm := r.Map(t)
	id := idOf(tm)
	tpl, _ := tm["stability_template"].([]any)
	if tm["name"] != "平台组" || tm["description"] != "说明" || len(tpl) != 2 || tpl[0] != "为什么离职？" ||
		tm["project_id"].(float64) != float64(proj) || tm["project_name"] != "项目一" ||
		tm["job_count"].(float64) != 0 || tm["candidate_count"].(float64) != 0 {
		t.Fatalf("created: %v", tm)
	}

	// name: required, unique, bounded
	wantErr(t, env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": "  "}), 400, "RECRUIT_TEAM_NAME_REQUIRED")
	wantErr(t, env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": strings.Repeat("组", 65)}), 400, "RECRUIT_TEAM_NAME_TOO_LONG")
	wantErr(t, env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": "平台组"}), 409, "RECRUIT_TEAM_NAME_TAKEN")
	wantErr(t, env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": "新组", "project_id": 999999}), 400, "RECRUIT_PROJECT_NOT_FOUND")
	env.Exec(t, `UPDATE projects SET deleted_at = now() WHERE id = $1`, proj)
	wantErr(t, env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": "新组", "project_id": proj}), 400, "RECRUIT_PROJECT_NOT_FOUND")
	if n := env.QueryInt(t, `SELECT count(*) FROM recruit_project_teams`); n != 1 {
		t.Fatalf("refused requests created teams (%d)", n)
	}
	// a team linked to a project that is deleted later shows no project name
	var list []map[string]any
	r = env.Do(t, recView, "GET", "/api/project-teams", nil)
	want(t, r, 200)
	r.Decode(t, &list)
	if len(list) != 1 || list[0]["project_name"] != nil {
		t.Fatalf("list: %v", list)
	}

	// partial update: what is not sent stays
	other := env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": "另一组"})
	want(t, other, 201)
	oid := idOf(other.Map(t))
	r = env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"stability_template": []string{"新问题"}})
	want(t, r, 200)
	if cstr2(t, env, "recruit_project_teams", id, "description") != "说明" || cstr2(t, env, "recruit_project_teams", id, "name") != "平台组" ||
		cstr2(t, env, "recruit_project_teams", id, "stability_template") != `["新问题"]` {
		t.Fatal("a template-only update must not touch the name or description")
	}
	want(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"name": "改名", "project_id": nil, "description": nil}), 200)
	if cstr2(t, env, "recruit_project_teams", id, "name") != "改名" || cstr2(t, env, "recruit_project_teams", id, "project_id") != "" ||
		cstr2(t, env, "recruit_project_teams", id, "description") != "" {
		t.Fatal("rename / unlink / clear not stored")
	}
	wantErr(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"name": "另一组"}), 409, "RECRUIT_TEAM_NAME_TAKEN")
	wantErr(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"name": " "}), 400, "RECRUIT_TEAM_NAME_REQUIRED")
	wantErr(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"project_id": 999999}), 400, "RECRUIT_PROJECT_NOT_FOUND")
	wantErr(t, env.Do(t, full, "PUT", "/api/project-teams/999999", map[string]any{"name": "x"}), 404, "RECRUIT_TEAM_NOT_FOUND")
	// renaming to itself is fine
	want(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"name": "改名"}), 200)

	// delete: refused while it has a vacancy
	env.Job(t, "岗位", oid)
	wantErr(t, env.Do(t, full, "DELETE", "/api/project-teams/"+itoa(oid), nil), 409, "RECRUIT_TEAM_HAS_JOBS")
	if n := env.QueryInt(t, `SELECT count(*) FROM recruit_project_teams WHERE id = $1`, oid); n != 1 {
		t.Fatal("a team with vacancies was deleted")
	}
	want(t, env.Do(t, full, "DELETE", "/api/project-teams/"+itoa(id), nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM recruit_project_teams WHERE id = $1`, id); n != 0 {
		t.Fatal("not deleted")
	}
	wantErr(t, env.Do(t, full, "DELETE", "/api/project-teams/"+itoa(id), nil), 404, "RECRUIT_TEAM_NOT_FOUND")
}

// cstr2 reads one text column of any table's row.
func cstr2(t *testing.T, env *testutil.Env, table string, id int, col string) string {
	t.Helper()
	var s *string
	if err := env.Pool.QueryRow(t.Context(), "SELECT "+col+"::text FROM "+table+" WHERE id = $1", id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	if s == nil {
		return ""
	}
	return *s
}

func TestRecruitTeamCounts(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	open, closed := env.Job(t, "Open", team), env.Job(t, "Closed", team)
	env.Exec(t, `UPDATE job_vacancies SET status = '已结束' WHERE id = $1`, closed)
	env.Candidate(t, "In pipeline", open, "")
	pooled := env.Candidate(t, "In pool", open, "")
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserved_at = now(), job_id = NULL WHERE id = $1`, pooled)
	trashed := env.Candidate(t, "In bin", open, "")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, trashed)
	hired := env.Candidate(t, "Hired", closed, "")
	env.Exec(t, `UPDATE candidates SET current_status = '已入职' WHERE id = $1`, hired)

	var teams []map[string]any
	r := env.Do(t, recView, "GET", "/api/project-teams", nil)
	r.Decode(t, &teams)
	tm := teams[0]
	if tm["job_count"].(float64) != 2 || tm["open_job_count"].(float64) != 1 || tm["candidate_count"].(float64) != 2 {
		t.Fatalf("team counts (stock figures: pipeline, live only): %v", tm)
	}
	var jobs []map[string]any
	r = env.Do(t, recView, "GET", "/api/jobs?project_team_id="+itoa(team), nil)
	r.Decode(t, &jobs)
	byTitle := map[string]map[string]any{}
	for _, j := range jobs {
		byTitle[j["title"].(string)] = j
	}
	if byTitle["Open"]["candidate_count"].(float64) != 1 || byTitle["Open"]["onboarded_count"].(float64) != 0 ||
		byTitle["Closed"]["candidate_count"].(float64) != 1 || byTitle["Closed"]["onboarded_count"].(float64) != 1 {
		t.Fatalf("job counts: %v", byTitle)
	}
}

func TestRecruitJobCRUD(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	team2 := env.ProjectTeam(t, "T2")

	r := env.Do(t, full, "POST", "/api/jobs", map[string]any{
		"title": " 后端工程师 ", "department": "技术中心", "project_team_id": team, "base_location": "无锡",
		"job_description": "JD", "headcount": 3, "salary_min": 15, "salary_max": 25,
	})
	want(t, r, 201)
	j := r.Map(t)
	id := idOf(j)
	if j["title"] != "后端工程师" || j["status"] != "招聘中" || j["headcount"].(float64) != 3 || j["project_team_name"] != "T" ||
		j["salary_min"].(float64) != 15 || j["candidate_count"].(float64) != 0 {
		t.Fatalf("created: %v", j)
	}
	// defaults
	r = env.Do(t, full, "POST", "/api/jobs", map[string]any{"title": "最少字段", "project_team_id": team})
	want(t, r, 201)
	if d := r.Map(t); d["headcount"].(float64) != 1 || d["status"] != "招聘中" || d["salary_min"] != nil || d["department"] != "" {
		t.Fatalf("defaults: %v", d)
	}

	ok := func() map[string]any { return map[string]any{"title": "T", "project_team_id": team} }
	with := func(k string, v any) map[string]any { b := ok(); b[k] = v; return b }
	for name, c := range map[string]struct {
		body map[string]any
		code string
	}{
		"no title":          {with("title", " "), "RECRUIT_JOB_TITLE_REQUIRED"},
		"title too long":    {with("title", strings.Repeat("a", 129)), "RECRUIT_FIELD_TOO_LONG"},
		"unknown team":      {with("project_team_id", 999999), "RECRUIT_FIELD_INVALID"},
		"no team":           {map[string]any{"title": "x"}, "RECRUIT_FIELD_INVALID"},
		"bad status":        {with("status", "暂停"), "RECRUIT_FIELD_INVALID"},
		"headcount zero":    {with("headcount", 0), "RECRUIT_FIELD_INVALID"},
		"negative salary":   {with("salary_min", -1), "RECRUIT_FIELD_INVALID"},
		"min above max":     {map[string]any{"title": "x", "project_team_id": team, "salary_min": 30, "salary_max": 20}, "RECRUIT_SALARY_RANGE"},
		"location too long": {with("base_location", strings.Repeat("a", 65)), "RECRUIT_FIELD_TOO_LONG"},
	} {
		if r := env.Do(t, full, "POST", "/api/jobs", c.body); r.Status != 400 || errCode(t, r) != c.code {
			t.Errorf("%s: want 400 %s, got %s", name, c.code, r)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM job_vacancies`); n != 2 {
		t.Fatalf("refused requests created vacancies (%d)", n)
	}

	// partial update
	want(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(id), map[string]any{"status": "已结束", "project_team_id": team2, "salary_max": nil}), 200)
	if cstr2(t, env, "job_vacancies", id, "status") != "已结束" || cstr2(t, env, "job_vacancies", id, "project_team_id") != itoa(team2) ||
		cstr2(t, env, "job_vacancies", id, "salary_max") != "" || cstr2(t, env, "job_vacancies", id, "salary_min") != "15" ||
		cstr2(t, env, "job_vacancies", id, "title") != "后端工程师" || cstr2(t, env, "job_vacancies", id, "headcount") != "3" {
		t.Fatal("partial update wrote the wrong columns")
	}
	// the salary check looks at the stored value as well as the sent one
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(id), map[string]any{"salary_max": 10}), 400, "RECRUIT_SALARY_RANGE")
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(id), map[string]any{"title": nil}), 400, "RECRUIT_JOB_TITLE_REQUIRED")
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(id), map[string]any{"project_team_id": 999999}), 400, "RECRUIT_FIELD_INVALID")
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(id), map[string]any{"headcount": 0}), 400, "RECRUIT_FIELD_INVALID")
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(id), map[string]any{"status": "x"}), 400, "RECRUIT_FIELD_INVALID")
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/999999", map[string]any{"title": "x"}), 404, "RECRUIT_JOB_NOT_FOUND")
	if cstr2(t, env, "job_vacancies", id, "salary_max") != "" {
		t.Fatal("a refused update changed the vacancy")
	}

	// filters
	names2 := func(q string) []string {
		var jobs []map[string]any
		r := env.Do(t, recView, "GET", "/api/jobs"+q, nil)
		want(t, r, 200)
		r.Decode(t, &jobs)
		out := []string{}
		for _, j := range jobs {
			out = append(out, j["title"].(string))
		}
		return out
	}
	if got := names2("?status=已结束"); !sameStrings(got, []string{"后端工程师"}) {
		t.Fatalf("status filter: %v", got)
	}
	if got := names2("?project_team_id=" + itoa(team)); !sameStrings(got, []string{"最少字段"}) {
		t.Fatalf("team filter: %v", got)
	}
	if got := names2("?base_location=无锡"); !sameStrings(got, []string{"后端工程师"}) {
		t.Fatalf("location filter: %v", got)
	}
	want(t, env.Do(t, recView, "GET", "/api/jobs?status=bad", nil), 400)
	want(t, env.Do(t, recView, "GET", "/api/jobs?project_team_id=x", nil), 400)
}

// rims' rule: a vacancy is refused (409 RECRUIT_JOB_IN_USE) only while live pipeline candidates hang on it.
// Candidates in the recycle bin do not block it and just lose their vacancy; the interviews and exams that
// remember the vacancy lose the reference and stay. The check ignores the owner scope.
func TestRecruitJobDeleteRule(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ('t_own_jobs', 'own+jobs', '', false, 'all', 'own') ON CONFLICT (code) DO UPDATE SET data_scope=EXCLUDED.data_scope, recruit_data_scope=EXCLUDED.recruit_data_scope`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_own_jobs' AND p.code IN ('recruit:view','recruit:edit','recruit:manage-jobs')
		ON CONFLICT DO NOTHING`)
	jobsOwn := env.CreateUser(t, "t-own-jobs", 0, "t_own_jobs")
	team := env.ProjectTeam(t, "T")
	del := func(who testutil.Identity, id int) *testutil.Resp { return env.Do(t, who, "DELETE", "/api/jobs/"+itoa(id), nil) }
	jobCount := func(id int) int { return env.QueryInt(t, `SELECT count(*) FROM job_vacancies WHERE id = $1`, id) }

	free := env.Job(t, "Free", team)
	want(t, del(full, free), 204)
	if jobCount(free) != 0 {
		t.Fatal("an unused vacancy was not deleted")
	}
	wantErr(t, del(full, free), 404, "RECRUIT_JOB_NOT_FOUND")

	// a live pipeline candidate blocks, whatever its status, and nothing changes
	for _, status := range []string{"待审", "已入职", "淘汰"} {
		job := env.Job(t, "Blocked "+status, team)
		c := env.Candidate(t, "P "+status, job, "")
		if status == "淘汰" {
			env.Exec(t, `UPDATE candidates SET current_status = '淘汰', rejection_reason = 'x', rejected_at = now() WHERE id = $1`, c)
		} else {
			env.Exec(t, `UPDATE candidates SET current_status = $2 WHERE id = $1`, c, status)
		}
		wantErr(t, del(full, job), 409, "RECRUIT_JOB_IN_USE")
		if jobCount(job) != 1 || cstr(t, env, c, "job_id") != itoa(job) {
			t.Fatalf("%s: a refused delete changed something", status)
		}
	}

	// pool and bin candidates, interviews and exams do not block; they lose the vacancy and stay
	job := env.Job(t, "Mixed", team)
	pooled := newCandidate(t, env, full, "Pooled", "13800000141", map[string]any{"job_id": job})
	want(t, env.Do(t, full, "POST", cpath(pooled, "/to-pool"), map[string]any{}), 200)
	binned := newCandidate(t, env, full, "Binned", "13800000142", map[string]any{"job_id": job})
	want(t, env.Do(t, full, "DELETE", cpath(binned, ""), nil), 204)
	other := env.Job(t, "Other", team)
	kept := env.Candidate(t, "Kept", other, "")
	env.Exec(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, job_id, recorded_by_user_id)
		VALUES ($1, now(), 'X', $2, 'u'), ($3, now(), 'Y', $2, 'u')`, pooled, job, kept)
	env.Exec(t, `INSERT INTO written_exams (candidate_id, job_id, questions, created_by_user_id) VALUES ($1, $2, '{}', 'u')`, binned, job)
	want(t, del(full, job), 204)
	if jobCount(job) != 0 {
		t.Fatal("the vacancy was not deleted")
	}
	for _, id := range []int{pooled, binned} {
		if cstr(t, env, id, "job_id") != "" || env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, id) != 1 {
			t.Fatalf("candidate %d must stay, without a vacancy", id)
		}
	}
	if cstr(t, env, pooled, "candidate_scope") != "pool" || cstr(t, env, binned, "deleted_at") == "" {
		t.Fatal("the pool / bin state must not change")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM interviews WHERE job_id IS NULL`); n != 2 {
		t.Fatalf("interviews must lose the vacancy and stay, %d have no vacancy", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM written_exams WHERE job_id IS NULL`); n != 1 {
		t.Fatalf("the exam must lose the vacancy and stay, %d have no vacancy", n)
	}
	if cstr(t, env, kept, "job_id") != itoa(other) {
		t.Fatal("a candidate of another vacancy was touched")
	}
	// a trashed candidate that is restored afterwards is a pipeline candidate without a vacancy
	want(t, env.Do(t, full, "POST", cpath(binned, "/restore"), nil), 200)

	// own scope: candidates the user cannot see still count (live) or still lose the vacancy (bin)
	onlyBinned := env.Job(t, "Only invisible bin", team)
	hidden := newCandidate(t, env, recB, "Hidden", "13800000143", map[string]any{"job_id": onlyBinned})
	want(t, env.Do(t, recB, "DELETE", cpath(hidden, ""), nil), 204)
	want(t, del(jobsOwn, onlyBinned), 204)
	if cstr(t, env, hidden, "job_id") != "" {
		t.Fatal("the invisible trashed candidate kept its deleted vacancy")
	}
	onlyLive := env.Job(t, "Only invisible live", team)
	live := newCandidate(t, env, recB, "HiddenLive", "13800000144", map[string]any{"job_id": onlyLive})
	if c := env.Do(t, jobsOwn, "GET", "/api/jobs", nil); strings.Contains(string(c.Body), `"candidate_count":1`) {
		t.Fatalf("the own-scope user must not count the invisible candidate: %s", c)
	}
	wantErr(t, del(jobsOwn, onlyLive), 409, "RECRUIT_JOB_IN_USE")
	if jobCount(onlyLive) != 1 || cstr(t, env, live, "job_id") != itoa(onlyLive) {
		t.Fatal("a refused delete changed something")
	}
}

// A team linked to a project that was soft-deleted shows no project at all (project_id and project_name both
// null: the foreign key's SET NULL does not fire on a soft delete), and saving the team with the unchanged
// project_id is not refused; only changing it to another project is validated.
func TestRecruitTeamWithSoftDeletedProject(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "客户")
	gone := env.Project(t, client, "将被删除", "PG")
	live := env.Project(t, client, "还在", "PL")
	r := env.Do(t, full, "POST", "/api/project-teams", map[string]any{"name": "关联组", "project_id": gone})
	want(t, r, 201)
	id := idOf(r.Map(t))
	env.Exec(t, `UPDATE projects SET deleted_at = now() WHERE id = $1`, gone)

	check := func(what string, m map[string]any) {
		t.Helper()
		if m["project_id"] != nil || m["project_name"] != nil {
			t.Fatalf("%s: a soft-deleted project must show as no project: %v", what, m)
		}
	}
	var list []map[string]any
	r = env.Do(t, recView, "GET", "/api/project-teams", nil)
	want(t, r, 200)
	r.Decode(t, &list)
	check("list", list[0])

	// PUT echoing the unchanged (stale) project_id is fine, and so is any other edit
	r = env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"name": "改名组", "project_id": gone})
	want(t, r, 200)
	check("put", r.Map(t))
	if cstr2(t, env, "recruit_project_teams", id, "name") != "改名组" {
		t.Fatal("the edit was not stored")
	}
	// changing to a project that does not exist, or is deleted, is still refused; to a live one is fine
	wantErr(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"project_id": 999999}), 400, "RECRUIT_PROJECT_NOT_FOUND")
	want(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"project_id": live}), 200)
	wantErr(t, env.Do(t, full, "PUT", "/api/project-teams/"+itoa(id), map[string]any{"project_id": gone}), 400, "RECRUIT_PROJECT_NOT_FOUND")
}
