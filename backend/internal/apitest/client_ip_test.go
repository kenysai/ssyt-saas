//go:build integration

package apitest

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// loginFrom sends a failed password sign-in from remoteAddr (the TCP peer the backend sees) with the given
// X-Forwarded-For ("" = none).
func loginFrom(t *testing.T, env *testutil.Env, remoteAddr, forwardedFor string) int {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/auth/login/local", bytes.NewReader([]byte(`{"username":"nobody","password":"Wrong1234"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	w := httptest.NewRecorder()
	env.Engine.ServeHTTP(w, req)
	return w.Code
}

// A client that is not a trusted proxy (the tests trust 127.0.0.1/8, production its nginx) cannot choose the address
// it is known by: an X-Forwarded-For it sends is ignored. Ten failed sign-ins, each claiming another address, use up
// the real address's limit, and the trail records the real address.
func TestSpoofedForwardedForFromAnUntrustedClientIsIgnored(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 10; i++ {
		if code := loginFrom(t, env, "192.0.2.50:4000", "198.51.100."+itoa(i+1)); code != 401 {
			t.Fatalf("attempt %d: %d", i+1, code)
		}
	}
	if code := loginFrom(t, env, "192.0.2.50:4001", "198.51.100.99"); code != 429 {
		t.Fatalf("the 11th attempt with yet another claimed address answered %d, want 429", code)
	}
	rows := auditRows(t, env, "action = 'login_failed'")
	if len(rows) == 0 {
		t.Fatal("no failed sign-in recorded")
	}
	for _, r := range rows {
		if s(r.IP) != "192.0.2.50" {
			t.Errorf("attempt recorded from %s, want the real address 192.0.2.50", s(r.IP))
		}
	}
}

// Behind the trusted proxy, the address it puts in X-Forwarded-For (nginx: the address of its client connection) is
// the client's: two clients behind the same proxy have a limit each.
func TestForwardedForFromTheTrustedProxyNamesTheClient(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 10; i++ {
		loginFrom(t, env, "127.0.0.1:5000", "203.0.113.7")
	}
	if code := loginFrom(t, env, "127.0.0.1:5000", "203.0.113.7"); code != 429 {
		t.Fatalf("the 11th attempt of 203.0.113.7 answered %d, want 429", code)
	}
	if code := loginFrom(t, env, "127.0.0.1:5000", "203.0.113.8"); code != 401 {
		t.Fatalf("another client behind the proxy answered %d, want 401 (its own limit)", code)
	}
	ips := map[string]bool{}
	for _, r := range auditRows(t, env, "action = 'login_failed'") {
		ips[s(r.IP)] = true
	}
	if !ips["203.0.113.7"] || !ips["203.0.113.8"] || len(ips) != 2 {
		t.Fatalf("recorded addresses %v, want the two clients", ips)
	}
}
