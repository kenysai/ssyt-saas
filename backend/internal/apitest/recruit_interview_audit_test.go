//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// What the interview routes leave in the audit log: the writes are recorded with their user; the invitation
// parser and the interviewer options are noise when they succeed (a refusal is still recorded).
func TestInterviewAudit(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Audited", "待审", 0)
	it := addInterview(t, env, recA, cid, nil)
	iid := idOf(it)
	want(t, env.Do(t, recA, "PUT", ipath(cid, "/"+itoa(iid)), map[string]any{"technical_feedback": "x"}), 200)
	tok := env.Do(t, recA, "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), nil).Map(t)["token"].(string)
	want(t, env.Do(t, recA, "POST", "/api/interviews/parse-link", map[string]any{"text": "5月1日 10:00"}), 200)
	want(t, env.Do(t, recA, "GET", "/api/interviews/interviewer-options", nil), 200)
	want(t, env.Do(t, recA, "GET", ipath(cid, ""), nil), 200)
	want(t, env.Do(t, recA, "GET", rangePath("2026-06-01T00:00:00Z", "2026-06-02T00:00:00Z", ""), nil), 200)
	want(t, env.Do(t, recA, "DELETE", ipath(cid, "/"+itoa(iid)), nil), 204)

	rows := auditRows(t, env, "route LIKE '/api/candidates/:id/interviews%' AND method <> 'GET'")
	var got []string
	for _, r := range rows {
		got = append(got, r.Method+" "+r.Action+" "+r.Category+" "+r.Outcome+" "+s(r.UserID)+" "+s(r.ResourceID))
	}
	c := itoa(cid)
	wantRows := []string{
		"POST create write success t-rec-a " + c,
		"PUT update write success t-rec-a " + c,
		"POST feedback_token write success t-rec-a " + c,
		"DELETE delete write success t-rec-a " + c,
	}
	if !sameStrings(got, wantRows) {
		t.Errorf("audit rows:\n got %v\nwant %v", got, wantRows)
	}
	for _, r := range auditRows(t, env, "") {
		if containsAny([]byte(r.Text), tok) {
			t.Errorf("the feedback token is in the audit log: %s", r.Route)
		}
	}
	if n := len(auditRows(t, env, "route IN ('/api/interviews/parse-link', '/api/interviews/interviewer-options')")); n != 0 {
		t.Errorf("a successful parse or options read is not audited, got %d rows", n)
	}
	reads := auditRows(t, env, "method = 'GET' AND (route LIKE '/api/candidates/:id/interviews%' OR route = '/api/interviews/range')")
	if len(reads) != 2 {
		t.Errorf("the reads of interviews are audited like other candidate reads, got %d rows", len(reads))
	}

	// a refusal is recorded
	wantErr(t, env.Do(t, noPerm, "POST", "/api/interviews/parse-link", map[string]any{"text": "x"}), 403, "FORBIDDEN")
	d := auditOne(t, env, "route = '/api/interviews/parse-link'")
	if d.Outcome != "denied" || d.Action != "parse_link" || s(d.UserID) != "t-none" {
		t.Errorf("denied parse: %+v", d)
	}
}
