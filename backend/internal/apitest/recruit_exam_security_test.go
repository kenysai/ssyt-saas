//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func wantTooMany(t *testing.T, r *testutil.Resp) {
	t.Helper()
	if r.Status != 429 || errCode(t, r) != "TOO_MANY_REQUESTS" {
		t.Fatalf("want 429 TOO_MANY_REQUESTS, got %s", r)
	}
	publicHeaders(t, r) // the answer of a limit carries the headers too
}

func rawGet(t *testing.T, env *testutil.Env, token string) *testutil.Resp {
	return env.Do(t, testutil.Anonymous, "GET", examLinkPath(token, ""), nil)
}

// One link is limited on its own: the 21st view in a minute is refused, another link is not affected.
func TestExamLinkIsLimitedPerToken(t *testing.T) {
	env := testutil.New(t)
	_, t1 := seedSentExam(t, env, examCandidate(t, env, 0), 0)
	_, t2 := seedSentExam(t, env, examCandidate(t, env, 0), 0)
	clearExamLimits(t, env)
	for i := 1; i <= 20; i++ {
		if r := rawGet(t, env, t1); r.Status != 200 {
			t.Fatalf("view %d: %s", i, r)
		}
	}
	wantTooMany(t, rawGet(t, env, t1))
	if r := rawGet(t, env, t2); r.Status != 200 {
		t.Errorf("another link is not affected: %s", r)
	}

	// the autosave: 12 a minute (every 15 seconds is 4)
	clearExamLimits(t, env)
	_, tok := seedStartedExam(t, env, examCandidate(t, env, 0), 600)
	clearExamLimits(t, env)
	for i := 1; i <= 12; i++ {
		if r := env.Do(t, testutil.Anonymous, "PUT", examLinkPath(tok, "/answers"), map[string]any{"seq": i, "answers": map[string]any{}}); r.Status != 200 {
			t.Fatalf("save %d: %s", i, r)
		}
	}
	wantTooMany(t, env.Do(t, testutil.Anonymous, "PUT", examLinkPath(tok, "/answers"), map[string]any{"seq": 13, "answers": map[string]any{}}))

	// start and submit: 6 a minute each
	clearExamLimits(t, env)
	for i := 1; i <= 6; i++ {
		if r := env.Do(t, testutil.Anonymous, "POST", examLinkPath(tok, "/start"), map[string]any{}); r.Status != 200 {
			t.Fatalf("start %d: %s", i, r)
		}
	}
	wantTooMany(t, env.Do(t, testutil.Anonymous, "POST", examLinkPath(tok, "/start"), map[string]any{}))
	clearExamLimits(t, env)
	for i := 1; i <= 6; i++ {
		env.Do(t, testutil.Anonymous, "POST", examLinkPath(tok, "/submit"), map[string]any{"answers": map[string]any{}}) // the first is taken, the rest are 409
	}
	wantTooMany(t, env.Do(t, testutil.Anonymous, "POST", examLinkPath(tok, "/submit"), map[string]any{"answers": map[string]any{}}))
}

// A room of candidates shares one address: the limit per address is wide, and it still exists.
func TestExamLinkIsLimitedPerAddress(t *testing.T) {
	env := testutil.New(t)
	var tokens []string
	for i := 0; i < 4; i++ {
		_, tok := seedSentExam(t, env, examCandidate(t, env, 0), 0)
		tokens = append(tokens, tok)
	}
	clearExamLimits(t, env)
	for i := 0; i < 60; i++ { // 4 links, 15 views each: no single link is over its 20
		if r := rawGet(t, env, tokens[i%4]); r.Status != 200 {
			t.Fatalf("view %d: %s", i+1, r)
		}
	}
	wantTooMany(t, rawGet(t, env, tokens[0]))
}

// Links that do not exist: after 30 in an hour the address is refused for more guesses, but a link that does exist
// keeps working (a room of candidates shares one address, and one of them must not be able to lock the others out).
func TestExamLinkMissesAreLimitedPerAddress(t *testing.T) {
	env := testutil.New(t)
	_, good := seedSentExam(t, env, examCandidate(t, env, 0), 0)
	eid, started := seedStartedExam(t, env, examCandidate(t, env, 0), 1800)
	clearExamLimits(t, env)
	for i := 1; i <= 30; i++ {
		token, _ := newTokenPair(t)
		wantErr(t, rawGet(t, env, token), 404, "RECRUIT_EXAM_LINK_INVALID")
		if i%10 == 0 { // keep under the per-address limit of the minute
			keys, _ := env.Redis.Keys(t.Context(), "ratelimit:exam-view:*").Result()
			for _, k := range keys {
				env.Redis.Del(t.Context(), k)
			}
		}
	}
	another, _ := newTokenPair(t)
	wantTooMany(t, rawGet(t, env, another))
	want(t, rawGet(t, env, good), 200)
	want(t, env.Do(t, testutil.Anonymous, "POST", examLinkPath(good, "/start"), map[string]any{}), 200)
	want(t, env.Do(t, testutil.Anonymous, "PUT", examLinkPath(started, "/answers"), map[string]any{"seq": 1, "answers": map[string]any{}}), 200)
	want(t, env.Do(t, testutil.Anonymous, "POST", examLinkPath(started, "/submit"), map[string]any{"answers": map[string]any{}}), 200)
	if examStr(t, env, eid, "status") != "submitted" {
		t.Error("the candidate with a valid link hands in while the address is blocked for guesses")
	}
}

func TestExamLinkIsNotAuditedAsAnAutosave(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedSentExam(t, env, cid, 600)
	secret := "秘密作答内容-77aa"

	want(t, examPub(t, env, "GET", token, "", nil), 200)
	want(t, examPub(t, env, "POST", token, "/start", map[string]any{}), 200)
	for i := 0; i < 3; i++ { // the start is idempotent and only the first one is an event
		want(t, examPub(t, env, "POST", token, "/start", map[string]any{}), 200)
	}
	for seq := 1; seq <= 3; seq++ {
		want(t, examPub(t, env, "PUT", token, "/answers", map[string]any{"seq": seq, "answers": map[string]any{"3": secret}}), 200)
	}
	want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{"3": secret}, "seq": 4}), 200)

	rows := auditRows(t, env, "route LIKE '/api/exam-link/%'")
	var got []string
	for _, r := range rows {
		got = append(got, r.Method+" "+r.Route+" "+r.Action+" "+r.Outcome+" user="+s(r.UserID))
	}
	wantRows := []string{
		"POST /api/exam-link/:token/start start_exam success user=<NULL>",
		"POST /api/exam-link/:token/submit submit_exam success user=<NULL>",
	}
	if !sameStrings(got, wantRows) {
		t.Fatalf("what the exam link leaves in the audit log (opening the page and the autosaves are not events):\n got %v\nwant %v", got, wantRows)
	}
	for _, r := range rows {
		if r.Details["exam_id"] != float64(eid) {
			t.Errorf("%s names the exam: %v", r.Route, r.Details)
		}
		if strings.Contains(r.Text, token) || strings.Contains(r.Text, secret) || strings.Contains(r.Text, examName) {
			t.Errorf("the token, an answer or the candidate's name is in the audit row: %s", r.Text)
		}
		if !strings.Contains(r.Path, "[redacted]") {
			t.Errorf("the path keeps the token out: %q", r.Path)
		}
	}
	for _, r := range auditRows(t, env, "") {
		if strings.Contains(r.Text, secret) || strings.Contains(r.Text, token) {
			t.Errorf("an answer or the token is in the audit log: %s %s", r.Method, r.Route)
		}
	}
}

// HR's side is audited by what it does; the new actions have their own words.
func TestExamHRActionsAreAudited(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, evs := generate(t, env, recA, cid, nil)
	eid := int(firstEvent(evs, "saved")["exam_id"].(float64))
	token := sendExam(t, env, cid, eid)
	want(t, env.Do(t, recA, "DELETE", epath(cid, "/"+itoa(eid)), nil), 200)

	var got []string
	for _, r := range auditRows(t, env, "route LIKE '/api/candidates/:id/exams%' AND method <> 'GET'") {
		got = append(got, r.Method+" "+r.Action+" "+r.Outcome+" "+s(r.UserID))
		if strings.Contains(r.Text, token) {
			t.Errorf("the token is in the audit log: %s", r.Text)
		}
	}
	wantRows := []string{"POST generate success t-rec-a", "POST send success t-rec-a", "DELETE delete success t-rec-a"}
	if !sameStrings(got, wantRows) {
		t.Errorf("audit rows:\n got %v\nwant %v", got, wantRows)
	}
}

// fillAddressLimit sets the counter of the address for a public exam route to its limit, as a room full of candidates
// would have by now; the next request of that kind is the one over it.
func fillAddressLimit(t *testing.T, env *testutil.Env, prefix string, limit int) {
	t.Helper()
	keys, err := env.Redis.Keys(t.Context(), "ratelimit:"+prefix+":*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("the counter of %s: %v %v", prefix, keys, err)
	}
	if err := env.Redis.Set(t.Context(), keys[0], limit, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
}

// Every public route has its own limit per address (the numbers are wide: a room shares one address).
func TestExamLinkRoutesHaveALimitPerAddress(t *testing.T) {
	env := testutil.New(t)
	_, token := seedStartedExam(t, env, examCandidate(t, env, 0), 600)
	for _, c := range []struct {
		prefix, method, suffix string
		limit                  int
		body                   any
	}{
		{"exam-view", "GET", "", 60, nil},
		{"exam-start", "POST", "/start", 30, map[string]any{}},
		{"exam-save", "PUT", "/answers", 300, map[string]any{"seq": 1, "answers": map[string]any{}}},
		{"exam-submit", "POST", "/submit", 30, map[string]any{"answers": map[string]any{}}},
	} {
		clearExamLimits(t, env)
		env.Do(t, testutil.Anonymous, c.method, examLinkPath(token, c.suffix), c.body) // the first request creates the counter
		fillAddressLimit(t, env, c.prefix, c.limit)
		wantTooMany(t, env.Do(t, testutil.Anonymous, c.method, examLinkPath(token, c.suffix), c.body))
	}
}
