//go:build integration

package apitest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/testutil"
)

// anonymousLimit is the recorder's default AnonymousLimit (the test environment does not change it).
const anonymousLimit = 20

func droppedAnonymous(t *testing.T, env *testutil.Env) float64 {
	t.Helper()
	r := env.Do(t, testutil.Admin, "GET", "/api/audit/status", nil)
	want(t, r, 200)
	c, _ := r.Map(t)["counters"].(map[string]any)
	v, ok := c["dropped_anonymous"].(float64)
	if !ok {
		t.Fatalf("the status endpoint must show dropped_anonymous: %v", c)
	}
	return v
}

func sumRepeats(rows []auditRow) int {
	n := 0
	for _, r := range rows {
		n += r.RepeatCount
	}
	return n
}

// A forged token and a different query string or id on every request used to give one row each: the table grew
// with every request anyone sent. Now one address's refusals merge per method and route.
func TestAuditFloodOfForgedTokensIsBounded(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 60; i++ {
		n := strconv.Itoa(i)
		forged := testutil.Token("forged-" + n)
		switch i % 3 {
		case 0:
			want(t, env.Do(t, forged, "GET", "/api/employees?page="+n+"&q=x"+n, nil), 401)
		case 1:
			want(t, env.Do(t, forged, "GET", "/api/employees/"+n+"?v="+n, nil), 401)
		case 2:
			want(t, env.Do(t, forged, "POST", "/api/clients?n="+n, map[string]any{"name": "c" + n}), 401) // a write
		}
	}
	rows := auditRows(t, env, "user_id IS NULL")
	if len(rows) != 3 || sumRepeats(rows) != 60 {
		t.Fatalf("60 forged requests over 3 routes: want 3 rows counting 60, got %d rows counting %d: %+v", len(rows), sumRepeats(rows), rows)
	}
	for _, r := range rows {
		if r.RepeatCount != 20 || r.Outcome != "denied" || r.Status != 401 {
			t.Errorf("row: %+v", r)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM clients`); n != 0 {
		t.Errorf("a refused write created %d clients", n)
	}

	// Security writes are stored synchronously one by one, but only up to the address's budget; the rest merge.
	for i := 0; i < 60; i++ {
		n := strconv.Itoa(i)
		want(t, env.Do(t, testutil.Token("forged-"+n), "POST", "/api/users?n="+n, map[string]any{"username": "u" + n}), 401)
	}
	if n := len(auditRowsNow(t, env, "route = '/api/users'")); n != anonymousLimit {
		t.Errorf("the first %d are stored at once, found %d", anonymousLimit, n)
	}
	users := auditRows(t, env, "route = '/api/users'")
	if len(users) != anonymousLimit+1 || sumRepeats(users) != 60 {
		t.Errorf("want %d rows counting 60, got %d rows counting %d", anonymousLimit+1, len(users), sumRepeats(users))
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE username LIKE 'u%'`); n != 0 {
		t.Errorf("a refused write created %d users", n)
	}
}

var routeParam = regexp.MustCompile(`[:*][A-Za-z_]+`)

// However many routes one address tries, it opens at most AnonymousLimit merged rows per window (plus the
// synchronous ones of its budget); everything turned away is counted on the status endpoint.
func TestAuditOneAddressCannotFillTheTable(t *testing.T) {
	env := testutil.New(t)
	before := droppedAnonymous(t, env)
	sent := 0
	for _, r := range env.Engine.Routes() {
		if r.Method != "GET" || r.Path == "/api/wecom/callback" { // public: a failed verification is a 403 (see audit_wecom_callback_test)
			continue
		}
		if r.Path == "/api/interview-feedback/:token" { // public (no login, so never a 401): the interviewer's link, see recruit_interview_public_test
			continue
		}
		path := routeParam.ReplaceAllString(r.Path, "1")
		if env.Do(t, testutil.Token("forged-"+strconv.Itoa(sent)), "GET", path+"?n="+strconv.Itoa(sent), nil).Status == 401 {
			sent++
		}
	}
	if sent < 3*anonymousLimit {
		t.Fatalf("only %d protected GET routes; the test needs more than the limit", sent)
	}
	rows := auditRows(t, env, "user_id IS NULL")
	dropped := droppedAnonymous(t, env) - before
	merged := 0
	for _, r := range rows {
		if audit.Classify("GET", r.Route).Category == audit.CategoryRead {
			merged++
		}
	}
	if merged != anonymousLimit || len(rows) > 2*anonymousLimit {
		t.Errorf("%d refused routes gave %d rows (%d merged), want %d merged and at most %d in all", sent, len(rows), merged, anonymousLimit, 2*anonymousLimit)
	}
	if int(dropped)+sumRepeats(rows) != sent {
		t.Errorf("every refused request is either in a row's repeat_count or counted as dropped: %d + %d != %d", sumRepeats(rows), int(dropped), sent)
	}
}

// A refused anonymous write that finds the queue full does not hold the request: it is dropped and counted at
// once. A signed-in user's write still waits briefly for room and is then written directly (here: into the
// stalled database, so it ends up in the log), never silently lost.
func TestAuditQueueFullAndNonReadEvents(t *testing.T) {
	env := testutil.New(t)
	gate := make(chan struct{})
	stalled := &gateSink{gate: gate}
	real := env.Audit.SwapSink(stalled)
	stalled.next = real
	released := false
	release := func() {
		if !released {
			released = true
			close(gate)
			env.Audit.SwapSink(real)
		}
	}
	defer release()
	for i := 0; i < 200; i++ { // pin the worker inside a write that does not finish
		env.Audit.Record(audit.Event{OccurredAt: time.Now(), Category: audit.CategoryWrite, Action: "pin", Outcome: audit.OutcomeSuccess, UserID: "pin"})
	}
	deadline := time.Now().Add(5 * time.Second)
	for env.Audit.Stats().QueueDepth != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	for i := 0; env.Audit.Stats().QueueDepth < 10000 && i < 20000; i++ { // fill the queue with writes
		env.Audit.Record(audit.Event{OccurredAt: time.Now(), Category: audit.CategoryWrite, Action: "fill", Outcome: audit.OutcomeSuccess, UserID: "fill"})
	}
	before := env.Audit.Stats()

	start := time.Now()
	for i := 0; i < 20; i++ {
		want(t, env.Do(t, testutil.Token("forged-"+strconv.Itoa(i)), "POST", "/api/clients", map[string]any{"name": "x"}), 401)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("20 refused anonymous writes on a full queue took %v", d)
	}
	st := env.Audit.Stats()
	if st.DroppedAnonymous-before.DroppedAnonymous != 20 || st.SpilledToLog != before.SpilledToLog {
		t.Errorf("they are dropped and counted, not written directly: before %+v after %+v", before, st)
	}

	// a signed-in user's write on the full queue: the request completes, the event is not silently lost
	start = time.Now()
	want(t, env.Do(t, testutil.Admin, "POST", "/api/clients", map[string]any{"name": "written during a stall"}), 201)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("a write on a full audit queue took %v", d)
	}
	if after := env.Audit.Stats(); after.SpilledToLog != st.SpilledToLog+1 {
		t.Errorf("the write's event went to the log: before %+v after %+v", st, after)
	}
	if env.QueryInt(t, `SELECT count(*) FROM clients WHERE name = 'written during a stall'`) != 1 {
		t.Error("the write itself happened")
	}
	release()
}

// The interviewer's public feedback routes take no login, so a forged token is a 404 (or a 429 once the rate limit
// is hit), never a 401. A flood of them from one address must stay inside the same anonymous budget: the rows are
// merged per method and route, and whatever is beyond the budget is counted as dropped.
func TestAuditFloodOfForgedFeedbackTokensIsBounded(t *testing.T) {
	env := testutil.New(t)
	clearFeedbackLimits(t, env)
	before := droppedAnonymous(t, env)
	const gets, posts = 80, 40
	statuses := map[int]int{}
	for i := 0; i < gets; i++ {
		n := strconv.Itoa(i)
		token := strings.Repeat("f", 40) + fmt.Sprintf("%03d", i) // a different, well-formed token each time
		statuses[limitedGet(t, env, token+"?v="+n).Status]++
	}
	for i := 0; i < posts; i++ {
		token := strings.Repeat("e", 40) + fmt.Sprintf("%03d", i)
		statuses[limitedPost(t, env, token, map[string]any{"technical_feedback": goodComment}).Status]++
	}
	if statuses[404] == 0 || statuses[429] == 0 || statuses[404]+statuses[429] != gets+posts {
		t.Fatalf("forged tokens are 404, and 429 beyond the rate limit: %v", statuses)
	}
	rows := auditRows(t, env, "route = '/api/interview-feedback/:token' AND user_id IS NULL")
	dropped := droppedAnonymous(t, env) - before
	// merged per address, method, route and status: GET and POST, each 404 and 429, whatever the token or query
	if len(rows) != 4 {
		t.Errorf("%d forged requests gave %d rows, want 4: %+v", gets+posts, len(rows), rows)
	}
	if int(dropped)+sumRepeats(rows) != gets+posts {
		t.Errorf("every refused request is in a row's repeat_count or counted as dropped: %d + %d != %d", sumRepeats(rows), int(dropped), gets+posts)
	}
	for _, r := range rows {
		if strings.Contains(r.Text, "fffffffff") || strings.Contains(r.Text, "eeeeeeeee") {
			t.Errorf("a forged token is in the audit log: %s", r.Route)
		}
	}
}
