//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestInterviewFeedbackTokenIssuing(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Token", "面试中", 0)
	iid := idOf(addInterview(t, env, recA, cid, nil))
	other := idOf(addInterview(t, env, recA, cid, nil))
	path := ipath(cid, "/"+itoa(iid)+"/feedback-token")
	issue := func(body any) map[string]any {
		r := env.Do(t, recA, "POST", path, body)
		want(t, r, 200)
		return r.Map(t)
	}
	eventsBefore := len(events(t, env, cid))

	first := issue(nil) // no body at all is fine
	tok := first["token"].(string)
	if len(tok) != 43 || strings.Trim(tok, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
		t.Fatalf("token %q: want 43 characters of base64url", tok)
	}
	if first["link"] != "/public/interview-feedback/"+tok {
		t.Errorf("link %v", first["link"])
	}
	exp, err := time.Parse(time.RFC3339, first["expiry"].(string))
	if err != nil || time.Until(exp) < 7*24*time.Hour-time.Minute || time.Until(exp) > 7*24*time.Hour+time.Minute {
		t.Errorf("a link lives 7 days: %v %v", first["expiry"], err)
	}
	if exp.Nanosecond()%1000 != 0 {
		t.Errorf("expiry must match PostgreSQL microsecond precision: %v", exp)
	}
	if istr(t, env, iid, "feedback_token") != tok {
		t.Error("the token is stored")
	}

	// a valid link is returned again, by an empty body or rotate:false
	for _, body := range []any{map[string]any{}, map[string]any{"rotate": false}} {
		again := issue(body)
		if again["token"] != tok || again["expiry"] != first["expiry"] {
			t.Errorf("a valid link is reused: %v", again)
		}
	}
	// another interview gets its own
	if o := env.Do(t, recA, "POST", ipath(cid, "/"+itoa(other)+"/feedback-token"), nil); o.Map(t)["token"] == tok {
		t.Error("tokens are per interview")
	}

	// rotate replaces it at once
	rotated := issue(map[string]any{"rotate": true})
	if rotated["token"] == tok || istr(t, env, iid, "feedback_token") != rotated["token"] {
		t.Errorf("rotate makes a new token: %v", rotated)
	}
	if env.QueryInt(t, `SELECT count(*) FROM interviews WHERE feedback_token = $1`, tok) != 0 {
		t.Error("the old token must be gone")
	}
	tok = rotated["token"].(string)

	// an expired link is replaced
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 minute' WHERE id = $1`, iid)
	renewed := issue(nil)
	if renewed["token"] == tok {
		t.Error("an expired link is replaced")
	}
	if e, _ := time.Parse(time.RFC3339, renewed["expiry"].(string)); time.Until(e) < 6*24*time.Hour {
		t.Errorf("the new link is fresh: %v", renewed["expiry"])
	}
	tok = renewed["token"].(string)

	// an answered link is replaced, and "answered" is cleared
	env.Exec(t, `UPDATE interviews SET feedback_submitted_at = now() WHERE id = $1`, iid)
	if again := issue(nil); again["token"] == tok || istr(t, env, iid, "feedback_submitted_at") != "" {
		t.Errorf("an answered link is replaced and the mark cleared: %v", again)
	}

	// the token never shows in any interview answer, and the interview says only that there is one
	tok = istr(t, env, iid, "feedback_token")
	list := env.Do(t, recA, "GET", ipath(cid, ""), nil)
	put := env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"technical_feedback": "x"})
	want(t, put, 200)
	if containsAny(list.Body, tok) || containsAny(put.Body, tok) {
		t.Fatal("the token itself is in an interview answer")
	}
	for _, it := range decodeList(t, list) {
		if it["id"] == float64(iid) && (it["has_feedback_token"] != true || it["feedback_token_expiry"] == nil || it["feedback_submitted_at"] != nil) {
			t.Errorf("the interview with a link: %v", it)
		}
		if it["id"] == float64(other) && it["has_feedback_token"] != true {
			t.Errorf("has_feedback_token is true for the other one too: %v", it)
		}
	}
	if len(events(t, env, cid)) != eventsBefore {
		t.Error("a feedback link is not a timeline event")
	}
	wantErr(t, env.Do(t, recA, "POST", path, map[string]any{"rotate": "yes"}), 400, "REQUEST_FIELD_INVALID")
	want(t, env.Do(t, testutil.Admin, "POST", path, nil), 200)
}
