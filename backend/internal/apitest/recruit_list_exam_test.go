//go:build integration

package apitest

import (
	"net/url"
	"reflect"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// exam inserts a written exam of the candidate straight into the table. score < 0 = no score yet.
func exam(t *testing.T, env *testutil.Env, cand int, status string, score int, rec string) {
	t.Helper()
	var sc, rc any
	if score >= 0 {
		sc = score
	}
	if rec != "" {
		rc = rec
	}
	// the table's checks (migration 000180) want a sent exam to have a link, a submitted one to have been started and
	// a graded one to say who graded it and when
	env.Exec(t, `INSERT INTO written_exams (candidate_id, status, questions, total_score, ai_recommendation, created_by_user_id,
			access_token_hash, token_expiry, sent_at, started_at, submitted_at, graded_at, grader)
		VALUES ($1, $2::text, '{}', $3, $4, 'dev_user',
			CASE WHEN $2::text = 'draft' THEN NULL ELSE sha256(gen_random_uuid()::text::bytea) END,
			CASE WHEN $2::text = 'draft' THEN NULL ELSE now() + interval '7 days' END,
			CASE WHEN $2::text = 'draft' THEN NULL ELSE now() END,
			CASE WHEN $2::text IN ('submitted', 'graded') THEN now() END,
			CASE WHEN $2::text IN ('submitted', 'graded') THEN now() END,
			CASE WHEN $2::text = 'graded' THEN now() END,
			CASE WHEN $2::text = 'graded' THEN 'llm' END)`, cand, status, sc, rc)
}

func TestRecruitCandidateListExam(t *testing.T) {
	env := testutil.New(t)
	ann := env.Candidate(t, "Ann", 0, "t-rec-a") // two graded exams: the best one shows
	bob := env.Candidate(t, "Bob", 0, "t-rec-a") // graded, cautious
	cat := env.Candidate(t, "Cat", 0, "t-rec-a") // only a sent and a submitted exam: not graded yet
	dan := env.Candidate(t, "Dan", 0, "t-rec-a") // no exam
	eve := env.Candidate(t, "Eve", 0, "t-rec-b") // somebody else's candidate
	for i, id := range []int{ann, bob, cat, dan, eve} {
		env.Exec(t, `UPDATE candidates SET created_at = now() - make_interval(days => $2::int) WHERE id = $1`, id, 5-i)
	}
	exam(t, env, ann, "graded", 60, "谨慎")
	exam(t, env, ann, "graded", 85, "推荐进面")
	exam(t, env, ann, "sent", -1, "")
	exam(t, env, bob, "graded", 55, "谨慎")
	exam(t, env, cat, "sent", -1, "")
	exam(t, env, cat, "submitted", 30, "不建议") // a partial score must not show before grading
	exam(t, env, eve, "graded", 95, "推荐进面")

	// the columns: best graded exam, null when there is none
	p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?sort=created_asc", nil))
	got := map[string][2]any{}
	for _, it := range p.Items {
		got[it["name"].(string)] = [2]any{it["exam_score"], it["exam_recommendation"]}
	}
	wantCols := map[string][2]any{
		"Ann": {float64(85), "推荐进面"}, "Bob": {float64(55), "谨慎"}, "Cat": {nil, nil}, "Dan": {nil, nil}, "Eve": {float64(95), "推荐进面"},
	}
	if !reflect.DeepEqual(got, wantCols) {
		t.Fatalf("columns: %v", got)
	}
	if p.Total != 5 || len(p.Items) != 5 {
		t.Fatalf("a candidate with several exams must stay one row: total %d, items %d", p.Total, len(p.Items))
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"?exam_rec=" + url.QueryEscape("推荐进面") + "&sort=created_asc", []string{"Ann", "Eve"}},
		{"?exam_rec=" + url.QueryEscape("谨慎") + "&sort=created_asc", []string{"Ann", "Bob"}}, // Ann has a graded 谨慎 exam too
		{"?exam_rec=" + url.QueryEscape("不建议"), []string{}},                                   // only a submitted one
		{"?exam_rec=none&sort=created_asc", []string{"Cat", "Dan"}},
		{"?exam_rec=nope", []string{}},
		{"?sort=exam_high", []string{"Eve", "Ann", "Bob", "Dan", "Cat"}}, // no exam last
		{"?sort=exam_low", []string{"Bob", "Ann", "Eve", "Dan", "Cat"}},
		{"?exam_rec=" + url.QueryEscape("推荐进面") + "&sort=exam_low", []string{"Ann", "Eve"}},
	}
	for _, c := range cases {
		if g := listNames(t, env, testutil.Admin, c.query); !reflect.DeepEqual(g, c.want) {
			t.Errorf("%s: got %v want %v", c.query, g, c.want)
		}
	}
	// the total follows the filter
	if p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?exam_rec=none", nil)); p.Total != 2 {
		t.Errorf("total with exam_rec=none: %d", p.Total)
	}

	// the owner scope still holds: recA never sees Eve, her exam or her score
	if g := listNames(t, env, recA, "?sort=exam_high"); !reflect.DeepEqual(g, []string{"Ann", "Bob", "Dan", "Cat"}) {
		t.Errorf("owner scope with exam sort: %v", g)
	}
	if g := listNames(t, env, recA, "?exam_rec="+url.QueryEscape("推荐进面")); !reflect.DeepEqual(g, []string{"Ann"}) {
		t.Errorf("owner scope with exam_rec: %v", g)
	}

	// a deleted candidate drops out of the list; the recycle bin still lists with the new columns
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, ann)
	if g := listNames(t, env, testutil.Admin, "?exam_rec="+url.QueryEscape("推荐进面")); !reflect.DeepEqual(g, []string{"Eve"}) {
		t.Errorf("after delete: %v", g)
	}
	trash := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates/trash", nil))
	if len(trash.Items) != 1 || trash.Items[0]["exam_score"] != float64(85) {
		t.Errorf("trash: %v", trash.Items)
	}
}
