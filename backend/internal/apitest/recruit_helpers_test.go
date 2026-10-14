//go:build integration

package apitest

import (
	"encoding/json"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

var (
	recA    = testutil.User("t-rec-a")    // recruit view+edit+offer, own candidates only
	recB    = testutil.User("t-rec-b")    // the same role, another person
	recView = testutil.User("t-rec-view") // recruit:view only, all candidates
	recDept = testutil.User("t-rec-dept") // recruit view+edit, department scope
	noPerm  = testutil.User("t-none")
	full    = testutil.User("t-full") // every recruit:* permission, scope all
)

// errCode is the machine code of an error answer.
func errCode(t *testing.T, r *testutil.Resp) string {
	t.Helper()
	var env struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &env); err != nil {
		t.Fatalf("decode error answer: %v (%s)", err, r.Body)
	}
	return env.Error.Code
}

// errDetails is the details object of an error answer.
func errDetails(t *testing.T, r *testutil.Resp) map[string]any {
	t.Helper()
	var env struct {
		Error struct {
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &env); err != nil {
		t.Fatal(err)
	}
	return env.Error.Details
}

// wantErr checks the HTTP status and the RECRUIT_* code.
func wantErr(t *testing.T, r *testutil.Resp, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want HTTP %d %s, got %s", status, code, r)
	}
	if got := errCode(t, r); got != code {
		t.Fatalf("want code %s, got %s (%s)", code, got, r)
	}
}

// newCandidate creates a candidate through the API as id and returns its id.
func newCandidate(t *testing.T, env *testutil.Env, id testutil.Identity, name, phone string, extra map[string]any) int {
	t.Helper()
	body := map[string]any{"name": name, "phone": phone, "resume_text": "resume of " + name}
	for k, v := range extra {
		body[k] = v
	}
	r := env.Do(t, id, "POST", "/api/candidates", body)
	want(t, r, 201)
	return idOf(r.Map(t))
}

func cpath(id int, suffix string) string { return "/api/candidates/" + itoa(id) + suffix }

// events lists a candidate's timeline rows (oldest first) as [type, content, from, to, operator].
func events(t *testing.T, env *testutil.Env, id int) [][5]string {
	t.Helper()
	rows, err := env.Pool.Query(t.Context(), `SELECT event_type, COALESCE(content,''), COALESCE(from_value,''),
		COALESCE(to_value,''), COALESCE(operator_user_id,'') FROM candidate_timeline_events WHERE candidate_id = $1 ORDER BY id`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][5]string
	for rows.Next() {
		var e [5]string
		if err := rows.Scan(&e[0], &e[1], &e[2], &e[3], &e[4]); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func eventTypes(evs [][5]string) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e[0]
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// cstr reads one text column of a candidate ("" for NULL).
func cstr(t *testing.T, env *testutil.Env, id int, col string) string {
	t.Helper()
	var s *string
	if err := env.Pool.QueryRow(t.Context(), "SELECT "+col+"::text FROM candidates WHERE id = $1", id).Scan(&s); err != nil {
		t.Fatalf("read %s of candidate %d: %v", col, id, err)
	}
	if s == nil {
		return ""
	}
	return *s
}

// errMessage is the message of an error answer.
func errMessage(t *testing.T, r *testutil.Resp) string {
	t.Helper()
	var env struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &env); err != nil {
		t.Fatal(err)
	}
	return env.Error.Message
}
