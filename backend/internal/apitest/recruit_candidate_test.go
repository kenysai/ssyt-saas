//go:build integration

package apitest

import (
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestRecruitCandidateCreate(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "平台组")
	job := env.Job(t, "后端工程师", team)

	r := env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{
		"name": " 张三 ", "phone": "138-0000-0000", "resume_text": "十年经验", "job_id": job,
		"email": "a@b.c", "years_of_experience": 10, "age": 33, "source": "BOSS", "expected_salary": "30K",
	})
	want(t, r, 201)
	d := r.Map(t)
	id := idOf(d)
	if d["name"] != "张三" || d["phone"] != "13800000000" || d["current_status"] != "待审" ||
		d["candidate_scope"] != "pipeline" || d["base_city"] != "未知" || d["analysis_status"] != "none" ||
		d["job_title"] != "后端工程师" || d["project_team_name"] != "平台组" || d["resume_text"] != "十年经验" {
		t.Fatalf("unexpected body: %v", d)
	}
	if cstr(t, env, id, "created_by_user_id") != "dev_user" || cstr(t, env, id, "phone") != "13800000000" ||
		cstr(t, env, id, "job_id") != itoa(job) || cstr(t, env, id, "deleted_at") != "" {
		t.Fatal("the row is not what the API said")
	}
	evs := events(t, env, id)
	if len(evs) != 1 || evs[0][0] != "候选人入库" || evs[0][1] != "由 Developer 录入" || evs[0][4] != "dev_user" {
		t.Fatalf("timeline: %v", evs)
	}

	// the creator is whoever is signed in, never a field of the request
	r = env.Do(t, recA, "POST", "/api/candidates", map[string]any{
		"name": "李四", "phone": "13900000001", "resume_text": "x", "created_by_user_id": "t-rec-b", "base_city": "无锡",
	})
	want(t, r, 201)
	id2 := idOf(r.Map(t))
	if cstr(t, env, id2, "created_by_user_id") != "t-rec-a" || cstr(t, env, id2, "base_city") != "无锡" {
		t.Fatal("owner must be the caller")
	}
}

func TestRecruitCandidateCreateValidation(t *testing.T) {
	env := testutil.New(t)
	ok := func() map[string]any {
		return map[string]any{"name": "Valid", "phone": "13800000001", "resume_text": "r"}
	}
	with := func(k string, v any) map[string]any { b := ok(); b[k] = v; return b }
	cases := []struct {
		name string
		body any
		code string
	}{
		{"no name", with("name", "  "), "RECRUIT_NAME_REQUIRED"},
		{"no phone", with("phone", ""), "RECRUIT_PHONE_REQUIRED"},
		{"phone without digits", with("phone", "abc"), "RECRUIT_PHONE_INVALID"},
		{"phone over 32 digits", with("phone", strings.Repeat("1", 33)), "RECRUIT_PHONE_INVALID"},
		{"no resume text", with("resume_text", " "), "RECRUIT_RESUME_TEXT_REQUIRED"},
		{"name too long", with("name", strings.Repeat("名", 65)), "RECRUIT_FIELD_TOO_LONG"},
		{"email too long", with("email", strings.Repeat("a", 129)), "RECRUIT_FIELD_TOO_LONG"},
		{"source too long", with("source", strings.Repeat("a", 33)), "RECRUIT_FIELD_TOO_LONG"},
		{"negative age", with("age", -1), "RECRUIT_FIELD_INVALID"},
		{"negative years", with("years_of_experience", -3), "RECRUIT_FIELD_INVALID"},
		{"unknown job", with("job_id", 999999), "RECRUIT_FIELD_INVALID"},
	}
	for _, c := range cases {
		r := env.Do(t, testutil.Admin, "POST", "/api/candidates", c.body)
		if r.Status != 400 || errCode(t, r) != c.code {
			t.Errorf("%s: want 400 %s, got %s", c.name, c.code, r)
		}
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/candidates", "{not json"), 400)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{"name": "x", "phone": "1", "resume_text": "r", "age": "old"}), 400)
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates`); n != 0 {
		t.Fatalf("refused requests left %d candidates", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events`); n != 0 {
		t.Fatalf("refused requests left %d events", n)
	}
}

func TestRecruitCandidateDuplicatePhone(t *testing.T) {
	env := testutil.New(t)
	first := newCandidate(t, env, testutil.Admin, "First", "13800000002", nil)

	// the same person written another way is the same number (full sees every candidate, so it is told the holder)
	r := env.Do(t, full, "POST", "/api/candidates", map[string]any{"name": "Second", "phone": "+86 138 0000 0002", "resume_text": "r"})
	wantErr(t, r, 409, "RECRUIT_PHONE_TAKEN")
	c, _ := errDetails(t, r)["conflict"].(map[string]any)
	if int(c["id"].(float64)) != first || c["name"] != "First" || c["phone"] != "13800000002" {
		t.Fatalf("conflict details: %v", c)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates`); n != 1 {
		t.Fatalf("a refused duplicate left %d rows", n)
	}

	// the placeholder is never compared
	newCandidate(t, env, testutil.Admin, "NoPhone1", "未识别", nil)
	newCandidate(t, env, testutil.Admin, "NoPhone2", "未识别", nil)

	// a trashed candidate does not hold its number
	want(t, env.Do(t, testutil.Admin, "DELETE", cpath(first, ""), nil), 204)
	newCandidate(t, env, testutil.Admin, "Third", "13800000002", nil)
}

func TestRecruitCandidateGet(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	env.Exec(t, `UPDATE recruit_project_teams SET stability_template = '["为什么离职?","期望?"]' WHERE id = $1`, team)
	job := env.Job(t, "Dev", team)
	env.Exec(t, `UPDATE job_vacancies SET salary_min = 15, salary_max = 25, job_description = 'JD' WHERE id = $1`, job)
	id := env.Candidate(t, "Ann", job, "t-rec-a")

	r := env.Do(t, testutil.Admin, "GET", cpath(id, ""), nil)
	want(t, r, 200)
	d := r.Map(t)
	tpl, _ := d["project_team_stability_template"].([]any)
	if d["name"] != "Ann" || d["job_salary_min"].(float64) != 15 || d["job_salary_max"].(float64) != 25 ||
		d["job_description"] != "JD" || len(tpl) != 2 || d["created_by_user_id"] != "t-rec-a" ||
		d["created_by_name"] != "Test Recruit A" || d["interview_count"].(float64) != 0 {
		t.Fatalf("detail: %v", d)
	}

	wantErr(t, env.Do(t, testutil.Admin, "GET", cpath(999999, ""), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "GET", "/api/candidates/abc", nil), 400, "REQUEST_PARAM_INVALID")
	// a trashed candidate is not found (the list of the bin is where it is)
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, id)
	wantErr(t, env.Do(t, testutil.Admin, "GET", cpath(id, ""), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

func TestRecruitCandidateUpdate(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	jobA, jobB := env.Job(t, "Alpha", team), env.Job(t, "Beta", team)
	id := newCandidate(t, env, recA, "Old Name", "13800000003", map[string]any{"job_id": jobA, "email": "o@x.y", "age": 30})
	other := newCandidate(t, env, testutil.Admin, "Other", "13800000004", nil)

	// partial update: only what is sent changes; null clears; the status and the owner are not fields
	r := env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{
		"name": "New Name", "email": nil, "years_of_experience": 7, "base_city": "上海",
		"current_status": "已入职", "created_by_user_id": "t-rec-b", "stability_assessment": "稳定",
		"stability_qa": []map[string]string{{"question": " 离职原因 ", "answer": "发展"}, {"question": "", "answer": ""}},
	})
	want(t, r, 200)
	if cstr(t, env, id, "name") != "New Name" || cstr(t, env, id, "email") != "" || cstr(t, env, id, "years_of_experience") != "7" ||
		cstr(t, env, id, "base_city") != "上海" || cstr(t, env, id, "age") != "30" || cstr(t, env, id, "job_id") != itoa(jobA) {
		t.Fatal("partial update wrote the wrong fields")
	}
	if cstr(t, env, id, "current_status") != "待审" || cstr(t, env, id, "created_by_user_id") != "t-rec-a" {
		t.Fatal("PUT must not change the status or the owner")
	}
	if cstr(t, env, id, "stability_qa") != `[{"answer": "发展", "question": "离职原因"}]` {
		t.Fatalf("stability_qa: %s", cstr(t, env, id, "stability_qa"))
	}
	evs := events(t, env, id)
	types := eventTypes(evs)
	if !sameStrings(types, []string{"候选人入库", "基础信息修改", "稳定性评估更新"}) {
		t.Fatalf("events: %v", evs)
	}
	if evs[1][1] != "姓名: Old Name → New Name；邮箱: o@x.y → 空；Base 城市: 未知 → 上海；工作年限: 空 → 7" {
		t.Fatalf("info event: %q", evs[1][1])
	}
	if evs[2][1] != "稳定" {
		t.Fatalf("stability event: %q", evs[2][1])
	}

	// nothing changed => no event
	want(t, env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"name": "New Name"}), 200)
	if n := len(events(t, env, id)); n != 3 {
		t.Fatalf("an update that changes nothing wrote an event (%d)", n)
	}

	// changing the job writes 目标职位变更
	want(t, env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"job_id": jobB}), 200)
	evs = events(t, env, id)
	if last := evs[len(evs)-1]; last[0] != "目标职位变更" || last[1] != "Alpha → Beta" {
		t.Fatalf("job event: %v", last)
	}
	want(t, env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"job_id": nil}), 200)
	if cstr(t, env, id, "job_id") != "" {
		t.Fatal("null job_id clears the vacancy")
	}

	// the phone: normalised, and unique among live candidates
	want(t, env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"phone": "139 0000 0009"}), 200)
	if cstr(t, env, id, "phone") != "13900000009" {
		t.Fatal("phone not normalised")
	}
	r = env.Do(t, recA, "PUT", cpath(id, ""), map[string]any{"phone": "13800000004", "name": "Should Not Stick"})
	wantErr(t, r, 409, "RECRUIT_PHONE_TAKEN")
	if cstr(t, env, id, "phone") != "13900000009" || cstr(t, env, id, "name") != "New Name" {
		t.Fatal("a refused update must change nothing")
	}
	_ = other

	// validation
	for name, c := range map[string]struct {
		body map[string]any
		code string
	}{
		"name null":      {map[string]any{"name": nil}, "RECRUIT_NAME_REQUIRED"},
		"name blank":     {map[string]any{"name": " "}, "RECRUIT_NAME_REQUIRED"},
		"phone null":     {map[string]any{"phone": nil}, "RECRUIT_PHONE_REQUIRED"},
		"phone invalid":  {map[string]any{"phone": "xx"}, "RECRUIT_PHONE_INVALID"},
		"unknown job":    {map[string]any{"job_id": 999999}, "RECRUIT_FIELD_INVALID"},
		"negative age":   {map[string]any{"age": -5}, "RECRUIT_FIELD_INVALID"},
		"city too long":  {map[string]any{"base_city": strings.Repeat("c", 65)}, "RECRUIT_FIELD_TOO_LONG"},
		"qa over 50":     {map[string]any{"stability_qa": make([]map[string]string, 51)}, "RECRUIT_FIELD_INVALID"},
		"source too big": {map[string]any{"source": strings.Repeat("s", 33)}, "RECRUIT_FIELD_TOO_LONG"},
	} {
		if r := env.Do(t, recA, "PUT", cpath(id, ""), c.body); r.Status != 400 || errCode(t, r) != c.code {
			t.Errorf("%s: want 400 %s, got %s", name, c.code, r)
		}
	}
	wantErr(t, env.Do(t, recA, "PUT", cpath(999999, ""), map[string]any{"name": "x"}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
}

// A talent pool candidate has no vacancy: giving it one through PUT is refused (use activation).
func TestRecruitPoolCandidateCannotGetAJobByUpdate(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	id := newCandidate(t, env, testutil.Admin, "Pooled", "13800000005", nil)
	want(t, env.Do(t, testutil.Admin, "POST", cpath(id, "/to-pool"), map[string]any{}), 200)
	wantErr(t, env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"job_id": job}), 400, "RECRUIT_POOL_CANDIDATE_NO_JOB")
	if cstr(t, env, id, "job_id") != "" {
		t.Fatal("the pool candidate got a job")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"job_id": nil, "name": "Renamed"}), 200)
}

// Two people entering the same number at the same moment: exactly one wins, the others are told who holds it
// (the unique index decides, not the pre-check).
func TestRecruitConcurrentSamePhone(t *testing.T) {
	env := testutil.New(t)
	const n = 8
	status := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := env.Do(t, testutil.Admin, "POST", "/api/candidates", map[string]any{
				"name": "Racer" + itoa(i), "phone": "13800000099", "resume_text": "r"})
			status[i] = r.Status
		}(i)
	}
	wg.Wait()
	created, conflicts := 0, 0
	for _, s := range status {
		switch s {
		case 201:
			created++
		case 409:
			conflicts++
		}
	}
	if created != 1 || conflicts != n-1 {
		t.Fatalf("statuses: %v", status)
	}
	if c := env.QueryInt(t, `SELECT count(*) FROM candidates`); c != 1 {
		t.Fatalf("%d rows", c)
	}
	if c := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events`); c != 1 {
		t.Fatalf("a losing request left %d events", c)
	}
}
