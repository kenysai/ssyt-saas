//go:build integration

package apitest

import (
	"reflect"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func listNames(t *testing.T, env *testutil.Env, id testutil.Identity, query string) []string {
	t.Helper()
	return names(listPage(t, env.Do(t, id, "GET", "/api/candidates"+query, nil)))
}

func TestRecruitCandidateListFilters(t *testing.T) {
	env := testutil.New(t)
	teamA, teamB := env.ProjectTeam(t, "TeamA"), env.ProjectTeam(t, "TeamB")
	jobA, jobB := env.Job(t, "Go 100% Dev", teamA), env.Job(t, "Designer", teamB)

	ann := env.Candidate(t, "Ann", jobA, "t-rec-a")
	bob := env.Candidate(t, "Bob", jobB, "t-rec-b")
	cat := env.Candidate(t, "Cat", 0, "t-rec-a")
	dan := env.Candidate(t, "Dan", jobA, "t-rec-b")
	env.Exec(t, `UPDATE candidates SET current_status = '面试中', ai_match_score = 90, years_of_experience = 8, base_city = '上海',
		education = '{"highest_degree": "硕士"}', created_at = now() - interval '4 days' WHERE id = $1`, ann)
	env.Exec(t, `UPDATE candidates SET current_status = '待约面', ai_match_score = 60, years_of_experience = 3, base_city = '无锡',
		education = '{"highest_degree":"本科"}', created_at = now() - interval '3 days' WHERE id = $1`, bob)
	env.Exec(t, `UPDATE candidates SET ai_match_score = 75, years_of_experience = 5, created_at = now() - interval '2 days' WHERE id = $1`, cat)
	env.Exec(t, `UPDATE candidates SET created_at = now() - interval '1 day', phone = '13555550000' WHERE id = $1`, dan)
	// in the talent pool, with tags, and one in the bin: neither is in the default list
	pool := env.Candidate(t, "Pooled", 0, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserved_at = now(), reserve_direction = '后端',
		reserve_reason = '薪资', reserve_tags = '["Go","K8s"]', resume_text = 'knows kubernetes' WHERE id = $1`, pool)
	trashed := env.Candidate(t, "Trashed", jobA, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, trashed)
	env.Exec(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, recorded_by_user_id)
		VALUES ($1, now(), 'X', 'dev_user'), ($1, now(), 'Y', 'dev_user')`, ann)

	ids := func(q string) []string { return listNames(t, env, testutil.Admin, q) }
	cases := []struct {
		query string
		want  []string
	}{
		{"", []string{"Dan", "Cat", "Bob", "Ann"}}, // newest first, pipeline only, no trash
		{"?sort=created_asc", []string{"Ann", "Bob", "Cat", "Dan"}},
		{"?sort=score_high", []string{"Ann", "Cat", "Bob", "Dan"}},
		{"?sort=score_low", []string{"Dan", "Bob", "Cat", "Ann"}},
		{"?status=面试中", []string{"Ann"}},
		{"?status=面试中&status_in=待约面,待审", []string{"Dan", "Cat", "Bob"}}, // status_in wins
		{"?job_id=" + itoa(jobA), []string{"Dan", "Ann"}},
		{"?job_title=100%25", []string{"Dan", "Ann"}}, // % is not a wildcard...
		{"?job_title=%25", []string{"Dan", "Ann"}},    // ...it matches itself
		{"?job_title=designer", []string{"Bob"}},      // case-insensitive
		{"?base_city=上海", []string{"Ann"}},
		{"?project_team_id=" + itoa(teamB), []string{"Bob"}},
		{"?keyword=an", []string{"Dan", "Ann"}},
		{"?keyword=13555550000", []string{"Dan"}},
		{"?keyword=kubernetes", []string{}}, // resume text is searched in the pool only
		{"?years_min=5", []string{"Cat", "Ann"}},
		{"?years_max=5", []string{"Cat", "Bob"}},
		{"?years_min=4&years_max=6", []string{"Cat"}},
		{"?degree=硕士", []string{"Ann"}}, // JSON written with and without a space after the colon
		{"?degree=本科", []string{"Bob"}},
		{"?creator_ids=t-rec-b", []string{"Dan", "Bob"}},
		{"?creator_ids=t-rec-b,t-rec-a&job_id=" + itoa(jobA), []string{"Dan", "Ann"}},
		{"?scope=pool", []string{"Pooled"}},
		{"?scope=pool&keyword=kubernetes", []string{"Pooled"}},
		{"?scope=pool&tag=Go", []string{"Pooled"}},
		{"?scope=pool&tag=Rust", []string{}},
		{"?scope=pool&tag=%22Go%22", []string{}}, // the tag is matched as a whole element, not as JSON text
		{"?scope=pool&direction=后端", []string{"Pooled"}},
		{"?scope=pool&reserve_reason=薪资", []string{"Pooled"}},
		{"?scope=all&sort=created_asc&status=待审&job_id=" + itoa(jobA), []string{"Dan"}},
		{"?scope=all&keyword=pool", []string{"Pooled"}},
	}
	for _, c := range cases {
		got := ids(c.query)
		if !reflect.DeepEqual(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("GET /api/candidates%s: got %v, want %v", c.query, got, c.want)
		}
	}

	// pagination
	p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?page=2&page_size=3", nil))
	if p.Total != 4 || p.Page != 2 || p.PageSize != 3 || len(p.Items) != 1 || p.Items[0]["name"] != "Ann" {
		t.Fatalf("page 2: %+v", p)
	}
	if p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?page_size=100000", nil)); p.PageSize != 500 {
		t.Fatalf("page size is capped at 500, got %d", p.PageSize)
	}

	// a row carries what the list shows
	all := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?job_id="+itoa(jobA)+"&sort=created_asc", nil))
	row := all.Items[0]
	if row["job_title"] != "Go 100% Dev" || row["project_team_name"] != "TeamA" || row["interview_count"].(float64) != 2 ||
		row["created_by_name"] != "Test Recruit A" || row["candidate_scope"] != "pipeline" {
		t.Fatalf("row: %v", row)
	}
	if _, has := row["ai_parsed_info"]; !has {
		t.Fatal("ai_parsed_info is in the full list")
	}
	light := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?light=true", nil))
	if _, has := light.Items[0]["ai_parsed_info"]; has {
		t.Fatal("?light=true leaves ai_parsed_info out")
	}

	// bad parameters
	for _, q := range []string{"?scope=nope", "?sort=nope", "?status=nope", "?status_in=待审,nope"} {
		if r := env.Do(t, testutil.Admin, "GET", "/api/candidates"+q, nil); r.Status != 400 {
			t.Errorf("%s: want 400, got %s", q, r)
		}
	}
	for _, q := range []string{"?job_id=x", "?page=x", "?years_min=x", "?project_team_id=x"} {
		want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates"+q, nil), 400)
	}
}

func TestRecruitCreatorOptions(t *testing.T) {
	env := testutil.New(t)
	env.Candidate(t, "A1", 0, "t-rec-a")
	env.Candidate(t, "A2", 0, "t-rec-a")
	env.Candidate(t, "B1", 0, "t-rec-b")
	env.Candidate(t, "Nobody", 0, "")
	gone := env.Candidate(t, "Gone", 0, "t-full")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, gone)

	var opts []map[string]string
	r := env.Do(t, testutil.Admin, "GET", "/api/candidates/creator-options", nil)
	want(t, r, 200)
	r.Decode(t, &opts)
	if len(opts) != 2 || opts[0]["id"] != "t-rec-a" || opts[0]["name"] != "Test Recruit A" || opts[1]["id"] != "t-rec-b" {
		t.Fatalf("options: %v", opts)
	}
	// an own-scope user is offered only itself
	r = env.Do(t, recA, "GET", "/api/candidates/creator-options", nil)
	r.Decode(t, &opts)
	if len(opts) != 1 || opts[0]["id"] != "t-rec-a" {
		t.Fatalf("own scope options: %v", opts)
	}
}

// A page number outside 1..1000000 is a 400 on the field (it used to overflow (page-1)*page_size into a negative
// OFFSET and answer 500), for the candidate list and the recycle bin alike.
func TestRecruitListRejectsPageOutOfRange(t *testing.T) {
	env := testutil.New(t)
	env.Candidate(t, "One", 0, "")
	for _, base := range []string{"/api/candidates", "/api/candidates/trash"} {
		for _, q := range []string{"?page=9223372036854775807", "?page=461168601842738792&page_size=20", "?page=1000001", "?page=0", "?page=-1"} {
			r := env.Do(t, testutil.Admin, "GET", base+q, nil)
			wantErr(t, r, 400, "RECRUIT_FIELD_INVALID")
			if d := errDetails(t, r); d["field"] != "page" {
				t.Errorf("%s%s: details %v", base, q, d)
			}
		}
		want(t, env.Do(t, testutil.Admin, "GET", base+"?page=1000000", nil), 200) // the last accepted page is simply empty
		want(t, env.Do(t, testutil.Admin, "GET", base+"?page=1", nil), 200)
		want(t, env.Do(t, testutil.Admin, "GET", base, nil), 200) // no page = page 1
	}
	if p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?page=1000000", nil)); len(p.Items) != 0 || p.Total != 1 {
		t.Fatalf("a far page is empty: %+v", p)
	}
}
