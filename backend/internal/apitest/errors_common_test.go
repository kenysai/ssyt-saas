//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// wantCoded checks an error answer: the HTTP status, the code, and that details holds (at least) the given values.
func wantCoded(t *testing.T, r *testutil.Resp, status int, code string, details map[string]any) {
	t.Helper()
	wantErr(t, r, status, code)
	got := errDetails(t, r)
	for k, v := range details {
		if got[k] != v {
			t.Fatalf("%s: details[%q] = %#v, want %#v (%s)", code, k, got[k], v, r)
		}
	}
}

// noLeak fails when an error answer carries any of the given texts (internal error text, SQL, Go field names).
func noLeak(t *testing.T, r *testutil.Resp, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if strings.Contains(string(r.Body), s) {
			t.Fatalf("the answer leaks %q: %s", s, r)
		}
	}
}

// failNextWrite makes every INSERT or UPDATE on table fail inside the database with a message holding secret, until
// the test ends, so a test can see what the client is told about an internal error.
func failNextWrite(t *testing.T, env *testutil.Env, table, secret string) {
	t.Helper()
	fn := "test_fail_" + table
	env.Exec(t, `CREATE FUNCTION `+fn+`() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION '`+secret+`'; END $$`)
	env.Exec(t, `CREATE TRIGGER `+fn+` BEFORE INSERT OR UPDATE ON `+table+` FOR EACH ROW EXECUTE FUNCTION `+fn+`()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER IF EXISTS `+fn+` ON `+table)
		env.Exec(t, `DROP FUNCTION IF EXISTS `+fn+`()`)
	})
}

func TestUnknownRouteIsAJSONNotFound(t *testing.T) {
	env := testutil.New(t)
	for _, c := range []struct {
		id           testutil.Identity
		method, path string
	}{
		{testutil.Anonymous, "GET", "/api/nope"},
		{testutil.Admin, "GET", "/api/nope"},
		{testutil.Admin, "POST", "/api/employees/1/nope"},
		{testutil.Anonymous, "GET", "/nope"},
	} {
		r := env.Do(t, c.id, c.method, c.path, nil)
		wantErr(t, r, 404, "ROUTE_NOT_FOUND")
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s %s: content type %q", c.method, c.path, ct)
		}
	}
}

func TestRateLimitedActivationSaysTooManyRequests(t *testing.T) {
	env := testutil.New(t)
	var last *testutil.Resp
	for i := 0; i < 31; i++ {
		last = env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/no-such-link/finish", map[string]any{"name": "x", "credential": map[string]any{}})
	}
	wantErr(t, last, 429, "TOO_MANY_REQUESTS")
}
