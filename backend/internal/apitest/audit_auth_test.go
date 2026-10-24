//go:build integration

package apitest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A sign-in is stored before the client sees the response: no flush is needed to find it.
func TestAuditSignInIsStoredSynchronously(t *testing.T) {
	env := testutil.New(t)
	id := "local-alice"
	env.CreateUser(t, id, 0, "hr")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-alice' WHERE id = $1`, id)
	env.WeComLoginCode("code-alice", "wx-alice")

	resp := env.DoHeader(t, testutil.Anonymous, "POST", "/api/auth/login", map[string]any{"code": "code-alice", "type": "qr"},
		map[string]string{"User-Agent": "audit-test-browser/1.0"})
	want(t, resp, 200)

	rows := auditRowsNow(t, env, "category = 'auth'") // NOT auditRows: no flush
	if len(rows) != 1 {
		t.Fatalf("the login must already be stored when the response arrives, got %d rows", len(rows))
	}
	r := rows[0]
	if r.Action != "login" || r.Outcome != "success" || s(r.UserID) != id || s(r.UserName) != id || r.Status != 200 {
		t.Errorf("login row: %+v", r)
	}
	if r.IP == nil || r.RequestID == nil || s(r.UserAgent) != "audit-test-browser/1.0" || r.Method != "POST" || r.Route != "/api/auth/login" {
		t.Errorf("request metadata missing: %+v", r)
	}
	if r.Details["method"] != "wecom" || len(r.Roles) != 1 || r.Roles[0] != "hr" {
		t.Errorf("how and as whom: %+v roles=%v", r.Details, r.Roles)
	}
	if rid := resp.Header.Get("X-Request-ID"); rid == "" || rid != s(r.RequestID) {
		t.Errorf("X-Request-ID %q must match the stored request id %q", rid, s(r.RequestID))
	}
}

// A secret in the address of a sign-in is not kept in the trail, whatever it is called.
func TestAuditLoginWithSecretsInTheQueryNeverStoresThem(t *testing.T) {
	env := testutil.New(t)
	env.CreateUser(t, "local-dave", 0, "hr")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-dave' WHERE id = 'local-dave'`)
	env.WeComLoginCode("code-dave", "wx-dave")
	env.Do(t, testutil.Anonymous, "POST", "/api/auth/login?password=QueryPassw0rd&token=QueryToken",
		map[string]any{"code": "code-dave", "type": "qr"})
	for _, r := range auditRows(t, env, "true") {
		for _, secret := range []string{"QueryPassw0rd", "QueryToken", "code-dave"} {
			if strings.Contains(r.Text, secret) {
				t.Errorf("%q stored in %s", secret, r.Text)
			}
		}
	}
}

func TestAuditWeComLogin(t *testing.T) {
	env := testutil.New(t)
	env.CreateUser(t, "local-wx", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-ok' WHERE id = 'local-wx'`)
	env.WeComLoginCode("code-ok", "wx-ok")
	env.WeComLoginCode("code-unbound", "wx-nobody")

	want(t, wecomLogin(t, env, "qr", "code-ok"), 200)
	want(t, wecomLogin(t, env, "qr", "code-unbound"), 401)

	rows := auditRowsNow(t, env, "category = 'auth'")
	if len(rows) != 2 {
		t.Fatalf("got %d rows", len(rows))
	}
	if ok := rows[0]; ok.Action != "login" || s(ok.UserID) != "local-wx" || ok.Details["method"] != "wecom" {
		t.Errorf("success: %+v", ok)
	}
	if bad := rows[1]; bad.Action != "login_failed" || bad.UserID != nil || bad.Details["reason"] != "wecom_not_bound" || bad.Details["method"] != "wecom" {
		t.Errorf("unbound: %+v", bad)
	}
	for _, r := range rows {
		if strings.Contains(r.Text, "code-ok") || strings.Contains(r.Text, "code-unbound") || strings.Contains(r.Text, "wx-nobody") {
			t.Errorf("the login code is stored: %s", r.Text)
		}
	}
}

// A sign-in the server could not complete (WeCom answered with an error, the link could not be claimed) signed
// nobody in: it is in the trail as a failed attempt with outcome "error", never as a "login" or "activate".
func TestAuditSignInThatFailsWithAServerErrorIsAFailedAttempt(t *testing.T) {
	env := testutil.New(t)

	// WeCom: WeCom itself failing (it answers -1, system busy) is a server-side error of the exchange. (A code WeCom
	// rejects, expired or used, is the client's: see TestAuditWeComLoginWithARejectedCodeIsAFailedAttempt.)
	wantErr(t, wecomLogin(t, env, "qr", testutil.WeComBusyCode), 502, "AUTH_WECOM_UNAVAILABLE")

	// Activation: the link is valid but claiming it fails in the database.
	id := newPasswordlessAccount(t, env, "broken-activation")
	token := tokenOf(invite(t, env, id).Path)
	env.Exec(t, `CREATE FUNCTION test_fail_invitation_claim() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'claim refused by test'; END $$`)
	env.Exec(t, `CREATE TRIGGER test_fail_invitation_claim BEFORE UPDATE ON user_invitations
		FOR EACH ROW EXECUTE FUNCTION test_fail_invitation_claim()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER IF EXISTS test_fail_invitation_claim ON user_invitations`)
		env.Exec(t, `DROP FUNCTION IF EXISTS test_fail_invitation_claim()`)
	})
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/finish",
		map[string]any{"name": "x", "credential": map[string]any{}}), 500)

	rows := auditRowsNow(t, env, "category = 'auth'") // synchronous: no flush
	if len(rows) != 2 {
		t.Fatalf("want 2 sign-in rows, got %d: %+v", len(rows), rows)
	}
	if r := rows[0]; r.Action != "login_failed" || r.Outcome != "error" || r.Status != 502 || r.UserID != nil ||
		r.Details["method"] != "wecom" || r.Details["reason"] != "wecom_error" {
		t.Errorf("WeCom sign-in error: %+v", r)
	}
	if r := rows[1]; r.Action != "activate_failed" || r.Outcome != "error" || r.Status != 500 || r.UserID != nil ||
		r.Details["method"] != "activation" || r.Details["reason"] != "error" {
		t.Errorf("activation error: %+v", r)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE action IN ('login', 'activate')`); n != 0 {
		t.Errorf("%d rows read like a successful sign-in", n)
	}
	for _, r := range rows {
		if strings.Contains(r.Text, token) || strings.Contains(r.Text, testutil.WeComBusyCode) {
			t.Errorf("a secret is stored: %s", r.Text)
		}
	}
}

func TestAuditLogout(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "erin", "wx-erin")

	req := env.DoWithToken(t, d.AccessToken, "POST", "/api/auth/logout")
	want(t, req, 204)
	rows := auditRowsNow(t, env, "action = 'logout'") // synchronous
	if len(rows) != 1 || s(rows[0].UserID) != "erin" || rows[0].Category != "auth" || rows[0].Outcome != "success" {
		t.Fatalf("logout row: %+v", rows)
	}
	if strings.Contains(rows[0].Text, d.AccessToken) {
		t.Error("the token is stored")
	}
}

func TestAuditTokenRefresh(t *testing.T) {
	env := testutil.New(t)
	env.CreateUser(t, "local-rf", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-rf' WHERE id = 'local-rf'`)
	env.WeComLoginCode("code-rf", "wx-rf")
	var d loginData
	wecomLogin(t, env, "qr", "code-rf").Decode(t, &d)

	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": d.RefreshToken}), 200)
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": "not-a-token"}), 401)

	rows := auditRows(t, env, "action = 'token_refresh'")
	if len(rows) != 2 {
		t.Fatalf("got %d refresh rows", len(rows))
	}
	if ok := rows[0]; ok.Outcome != "success" || s(ok.UserID) != "local-rf" || ok.Category != "auth" {
		t.Errorf("success: %+v", ok)
	}
	if bad := rows[1]; bad.Outcome != "failure" || bad.UserID != nil || bad.Status != 401 || bad.Details["reason"] != "invalid_token" {
		t.Errorf("failure: %+v", bad)
	}
	for _, r := range rows {
		if strings.Contains(r.Text, d.RefreshToken) || strings.Contains(r.Text, "not-a-token") {
			t.Errorf("a refresh token is stored: %s", r.Text)
		}
	}
}

func TestAuditActivationAndPasskeyLogin(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "gina")
	token := tokenOf(invite(t, env, id).Path)

	// a wrong link first: refused, and the link itself is not stored
	bad := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/WRONGLINKSECRET/finish", map[string]any{"name": "x", "credential": map[string]any{}})
	want(t, bad, 404)
	device := testutil.NewSoftAuthenticator(t, testRPID, testOrigin)
	resp := activate(t, env, token, device)
	want(t, resp, 200)

	rows := auditRows(t, env, "action IN ('activate','activate_failed')")
	if len(rows) != 2 {
		t.Fatalf("got %d activation rows: %+v", len(rows), rows)
	}
	if r := rows[0]; r.Action != "activate_failed" || r.Outcome != "failure" || r.Details["reason"] != "invalid_link" || r.UserID != nil {
		t.Errorf("failed activation: %+v", r)
	}
	if r := rows[1]; r.Action != "activate" || r.Outcome != "success" || s(r.UserID) != id || r.Details["method"] != "activation" {
		t.Errorf("activation: %+v", r)
	}
	for _, r := range rows {
		if strings.Contains(r.Text, "WRONGLINKSECRET") || strings.Contains(r.Text, token) {
			t.Errorf("an activation link is stored: %s", r.Text)
		}
		if r.Path != "/api/auth/activate/[redacted]/finish" {
			t.Errorf("path %q: the token must be redacted", r.Path)
		}
	}

	// passkey sign-in: success and failure
	begin := env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/begin", nil)
	want(t, begin, 200)
	var lb struct {
		Challenge string          `json:"challenge"`
		Options   json.RawMessage `json:"options"`
	}
	begin.Decode(t, &lb)
	var opts struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	_ = json.Unmarshal(lb.Options, &opts)
	assertion := device.Assert(t, opts.PublicKey.Challenge, []byte(id))
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/finish",
		map[string]any{"challenge": lb.Challenge, "assertion": json.RawMessage(assertion)}), 200)
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/finish",
		map[string]any{"challenge": "no-such-challenge", "assertion": json.RawMessage(`{"id":"x"}`)}), 401)

	logins := auditRowsNow(t, env, "action IN ('login','login_failed')") // synchronous
	if len(logins) != 2 {
		t.Fatalf("got %d passkey rows: %+v", len(logins), logins)
	}
	if ok := logins[0]; ok.Action != "login" || s(ok.UserID) != id || ok.Details["method"] != "passkey" {
		t.Errorf("passkey login: %+v", ok)
	}
	if bad := logins[1]; bad.Action != "login_failed" || bad.UserID != nil || bad.Details["reason"] != "passkey_failed" || bad.Outcome != "failure" {
		t.Errorf("passkey failure: %+v", bad)
	}
	for _, r := range logins {
		if strings.Contains(r.Text, string(assertion)) || strings.Contains(r.Text, "no-such-challenge") || strings.Contains(r.Text, lb.Challenge) {
			t.Errorf("assertion material stored: %s", r.Text)
		}
	}
	// the begin ceremony itself is not an event
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE route LIKE '%/begin'`); n != 0 {
		t.Errorf("%d ceremony-start rows; they are noise", n)
	}
}

// A request that never reaches a handler (rate limit) is still a failed attempt: here a link tried over and over.
func TestAuditRateLimitedActivationIsRecorded(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 32; i++ {
		env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/no-such-link/finish", map[string]any{"name": "x", "credential": map[string]any{}})
	}
	rows := auditRows(t, env, "status = 429")
	if len(rows) == 0 {
		t.Fatal("rate-limited attempts must be in the trail")
	}
	if r := rows[0]; r.Action != "activate_failed" || r.Summary == nil || *r.Summary != "rate limited" {
		t.Errorf("rate limited row: %+v", r)
	}
}

// A WeCom code that WeCom rejects (expired, already used, unknown: errcode 40029/40163/42003) is the client's
// problem, not the server's: 401 AUTH_WECOM_CODE_INVALID (it used to be a 500 "服务器出错了"), a failed sign-in in
// the trail; the code is not stored. A WeCom account outside the enterprise is AUTH_WECOM_USER_NOT_IN_ORG.
func TestAuditWeComLoginWithARejectedCodeIsAFailedAttempt(t *testing.T) {
	env := testutil.New(t)
	env.WeComLoginCode("code-outsider", "")
	for _, typ := range []string{"qr", "oauth"} {
		r := wecomLogin(t, env, typ, "code-wecom-rejects")
		wantErr(t, r, 401, "AUTH_WECOM_CODE_INVALID")
		noLeak(t, r, "40029", "invalid code")
		wantErr(t, wecomLogin(t, env, typ, "code-outsider"), 400, "AUTH_WECOM_USER_NOT_IN_ORG")
	}
	rows := auditRowsNow(t, env, "category = 'auth'")
	if len(rows) != 4 {
		t.Fatalf("want 4 sign-in rows, got %d: %+v", len(rows), rows)
	}
	for i, r := range rows {
		reason := "wecom_code_invalid"
		if i%2 == 1 {
			reason = "wecom_not_member"
		}
		if r.Action != "login_failed" || r.Outcome != "failure" || r.UserID != nil || r.Details["method"] != "wecom" ||
			r.Details["reason"] != reason {
			t.Errorf("row %d: %+v", i, r)
		}
		if strings.Contains(r.Text, "code-wecom-rejects") || strings.Contains(r.Text, "code-outsider") {
			t.Errorf("the login code is stored: %s", r.Text)
		}
	}
}
