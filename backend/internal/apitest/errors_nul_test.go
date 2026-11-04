//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const nul = "bad\x00text"

// Postgres cannot store a NUL character in text: the free-text inputs of the recruit module (candidates, jobs, project
// teams, notes, offers, status changes) refuse it as 400 RECRUIT_FIELD_INVALID naming the field, and store nothing.
func TestRecruitTextWithANULIsRefused(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "团队")
	job := env.Job(t, "岗位", team)
	cand := env.Candidate(t, "候选人", job, "dev_user")
	field := func(r any, f string) {
		t.Helper()
		resp := r.(*testutil.Resp)
		wantErr(t, resp, 400, "RECRUIT_FIELD_INVALID")
		if d := errDetails(t, resp); d["field"] != f {
			t.Errorf("details %v, want field %s", d, f)
		}
	}
	field(env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{"name": nul, "phone": "13800000011", "resume_text": "x"}), "name")
	field(env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{"name": "甲", "phone": "13800000011", "resume_text": "a\x00b"}), "resume_text")
	field(env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{"name": "甲", "phone": "13800000011", "resume_text": "x", "email": nul}), "email")
	field(env.Do(t, testutil.Admin, "PUT", cpath(cand, ""), map[string]any{"base_city": nul}), "base_city")
	field(env.Do(t, testutil.Admin, "PUT", cpath(cand, ""), map[string]any{"stability_qa": []map[string]any{{"question": "q", "answer": nul}}}), "answer")
	field(env.Do(t, testutil.Admin, "POST", cpath(cand, "/timeline"), map[string]any{"content": nul}), "content")
	field(env.Do(t, testutil.Admin, "POST", cpath(cand, "/to-pool"), map[string]any{"reason": "r", "note": nul}), "note")
	field(env.Do(t, testutil.Admin, "POST", "/api/jobs", map[string]any{"title": nul, "project_team_id": team}), "title")
	field(env.Do(t, testutil.Admin, "PUT", "/api/jobs/"+itoa(job), map[string]any{"job_description": nul}), "job_description")
	field(env.Do(t, testutil.Admin, "POST", "/api/project-teams", map[string]any{"name": nul}), "name")
	field(env.Do(t, testutil.Admin, "PUT", "/api/project-teams/"+itoa(team), map[string]any{"stability_template": []string{"ok", nul}}), "stability_template")

	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE name LIKE 'bad%' OR base_city LIKE 'bad%'`); n != 0 {
		t.Fatalf("%d candidates stored a refused text", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE content LIKE 'bad%'`); n != 0 {
		t.Fatal("a refused note was stored")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM job_vacancies WHERE title LIKE 'bad%' OR job_description LIKE 'bad%'`); n != 0 {
		t.Fatal("a refused job text was stored")
	}
	// ordinary text still goes through
	want(t, env.Do(t, testutil.Admin, "POST", cpath(cand, "/timeline"), map[string]any{"content": "好"}), 201)
}

// The other modules do not name the field, but a NUL in a text is a 400 REQUEST_TEXT_INVALID from the shared database
// error mapping (it used to be a 500), and nothing is stored.
func TestTextWithANULInOtherModulesIsA400(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	client := env.Client(t, "客户")
	emp := env.Employee(t, "员工")
	for _, c := range []struct {
		method, path string
		body         map[string]any
	}{
		{"POST", "/api/employees", map[string]any{"name": nul, "company_id": cid}},
		{"PUT", "/api/employees/" + itoa(emp), map[string]any{"name": "员工", "address": nul}},
		{"POST", "/api/clients", map[string]any{"name": nul}},
		{"PUT", "/api/clients/" + itoa(client), map[string]any{"name": "客户", "contact_phone": nul}},
		{"POST", "/api/projects", map[string]any{"client_id": client, "name": nul, "bu_id": env.BU(t)}},
		{"POST", "/api/departments", map[string]any{"name": nul}},
	} {
		r := env.Do(t, testutil.Admin, c.method, c.path, c.body)
		wantErr(t, r, 400, "REQUEST_TEXT_INVALID")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE name LIKE 'bad%'`) +
		env.QueryInt(t, `SELECT count(*) FROM clients WHERE name LIKE 'bad%'`) +
		env.QueryInt(t, `SELECT count(*) FROM projects WHERE name LIKE 'bad%'`) +
		env.QueryInt(t, `SELECT count(*) FROM departments WHERE name LIKE 'bad%'`); n != 0 {
		t.Fatalf("%d rows stored a refused text", n)
	}
}
