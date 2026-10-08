//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

type loginData struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         struct {
		UserID string   `json:"user_id"`
		Roles  []string `json:"roles"`
	} `json:"user"`
}

func wecomLogin(t *testing.T, env *testutil.Env, typ, code string) *testutil.Resp {
	t.Helper()
	return env.Do(t, testutil.Anonymous, "POST", "/api/auth/login", map[string]any{"code": code, "type": typ})
}

// A bound WeCom identity signs in as its local account: the token carries the
// local account id and roles, and the account's permissions apply (both the QR
// and the OAuth exchange). Regression: login used the WeCom userid as the user
// id, which has no roles, so the user landed on an empty system.
func TestWeComLoginSignsInTheBoundLocalAccount(t *testing.T) {
	env := testutil.New(t)
	env.CreateUser(t, "local-hr", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-hr' WHERE id = 'local-hr'`)

	for _, typ := range []string{"qr", "oauth"} {
		env.WeComLoginCode("code-"+typ, "wx-hr")
		resp := wecomLogin(t, env, typ, "code-"+typ)
		if resp.Status != 200 {
			t.Fatalf("%s login = %s, want 200", typ, resp)
		}
		var d loginData
		resp.Decode(t, &d)
		if d.User.UserID != "local-hr" {
			t.Errorf("%s: token user = %q, want the bound local account local-hr (not the WeCom userid)", typ, d.User.UserID)
		}
		if len(d.User.Roles) == 0 {
			t.Errorf("%s: login response carries no roles", typ)
		}

		me := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me/permissions")
		if me.Status != 200 {
			t.Fatalf("%s: permissions = %s, want 200", typ, me)
		}
		var perms struct {
			Permissions []string `json:"permissions"`
		}
		me.Decode(t, &perms)
		if len(perms.Permissions) == 0 {
			t.Errorf("%s: the bound account should have its role permissions", typ)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE last_login_at IS NOT NULL AND id = 'local-hr'`); n != 1 {
		t.Errorf("last_login_at was not recorded")
	}
}

func TestWeComLoginRejectsAnUnboundIdentity(t *testing.T) {
	env := testutil.New(t)
	env.WeComLoginCode("code-unbound", "wx-nobody")

	resp := wecomLogin(t, env, "qr", "code-unbound")
	if resp.Status != 401 {
		t.Fatalf("unbound login = %s, want 401", resp)
	}
	if !strings.Contains(string(resp.Body), "绑定") {
		t.Errorf("body = %s, want a message telling the user to bind first", resp.Body)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = 'wx-nobody'`); n != 0 {
		t.Errorf("an account was auto-created for an unbound WeCom identity")
	}
}

func TestWeComLoginRejectsADisabledBoundAccount(t *testing.T) {
	env := testutil.New(t)
	env.CreateUser(t, "local-off", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-off', status = 'disabled' WHERE id = 'local-off'`)
	env.WeComLoginCode("code-off", "wx-off")

	if resp := wecomLogin(t, env, "qr", "code-off"); resp.Status != 401 {
		t.Fatalf("disabled account login = %s, want 401", resp)
	}
}

func TestWeComLoginRejectsInvalidAndNonMemberCodes(t *testing.T) {
	env := testutil.New(t)
	env.WeComLoginCode("code-outsider", "") // valid code, not an enterprise member

	if resp := wecomLogin(t, env, "qr", "never-issued"); resp.Status == 200 {
		t.Errorf("invalid code logged in: %s", resp)
	}
	if resp := wecomLogin(t, env, "oauth", "code-outsider"); resp.Status == 200 {
		t.Errorf("non-member logged in: %s", resp)
	}
}

func TestWeComRefreshTokenUsesTheLocalAccount(t *testing.T) {
	env := testutil.New(t)
	env.CreateUser(t, "local-refresh", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-refresh' WHERE id = 'local-refresh'`)
	env.WeComLoginCode("code-refresh", "wx-refresh")

	var login loginData
	wecomLogin(t, env, "qr", "code-refresh").Decode(t, &login)

	resp := env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": login.RefreshToken})
	if resp.Status != 200 {
		t.Fatalf("refresh = %s, want 200", resp)
	}
	var refreshed loginData
	resp.Decode(t, &refreshed)
	if refreshed.User.UserID != "local-refresh" || refreshed.AccessToken == "" || refreshed.AccessToken == login.AccessToken {
		t.Errorf("refresh result = %+v, want a new access token for local-refresh", refreshed.User)
	}
	if got := env.DoWithToken(t, refreshed.AccessToken, "GET", "/api/auth/me/permissions"); got.Status != 200 {
		t.Errorf("refreshed token rejected: %s", got)
	}

	// Disabling the account takes effect at the next refresh.
	env.Exec(t, `UPDATE users SET status = 'disabled' WHERE id = 'local-refresh'`)
	if again := env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": login.RefreshToken}); again.Status != 401 {
		t.Errorf("refresh for a disabled account = %s, want 401", again)
	}
}

// ---- idle session timeout ----

func loginAs(t *testing.T, env *testutil.Env, userID, wecomID string) loginData {
	t.Helper()
	env.CreateUser(t, userID, 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = $2 WHERE id = $1`, userID, wecomID)
	env.WeComLoginCode("code-"+userID, wecomID)
	resp := wecomLogin(t, env, "qr", "code-"+userID)
	if resp.Status != 200 {
		t.Fatalf("login = %s", resp)
	}
	var d loginData
	resp.Decode(t, &d)
	return d
}

func sessionKey(t *testing.T, env *testutil.Env, accessToken string) string {
	t.Helper()
	claims, err := env.JWT.ValidateAccessToken(accessToken)
	if err != nil {
		t.Fatalf("access token: %v", err)
	}
	return "auth:session:" + claims.SessionKey()
}

// The session lives for the configured idle time, not for a fixed day.
func TestSessionLivesForTheConfiguredIdleTimeout(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "idle-ttl", "wx-idle-ttl")

	ttl, err := env.Redis.TTL(t.Context(), sessionKey(t, env, d.AccessToken)).Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 29*time.Minute || ttl > 30*time.Minute {
		t.Errorf("session TTL = %v, want about 30m (the idle timeout)", ttl)
	}
}

// Any authenticated request is activity and pushes the expiry out again.
func TestAnAuthenticatedRequestRenewsTheSession(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "idle-renew", "wx-idle-renew")
	key := sessionKey(t, env, d.AccessToken)

	// The user has been idle for a while: only 2 minutes are left.
	if err := env.Redis.Expire(t.Context(), key, 2*time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if resp := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me/permissions"); resp.Status != 200 {
		t.Fatalf("request = %s, want 200", resp)
	}
	ttl, _ := env.Redis.TTL(t.Context(), key).Result()
	if ttl <= 29*time.Minute {
		t.Errorf("TTL after activity = %v, want it renewed to about 30m", ttl)
	}
}

// Once the session has idled out the access token stops working, even though the
// token itself has not expired.
func TestAnIdledOutSessionRejectsTheAccessToken(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "idle-gone", "wx-idle-gone")

	if err := env.Redis.Del(t.Context(), sessionKey(t, env, d.AccessToken)).Err(); err != nil {
		t.Fatal(err)
	}
	if resp := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me/permissions"); resp.Status != 401 {
		t.Errorf("request after the session idled out = %s, want 401", resp)
	}
}

// Refreshing must not revive an idled-out session: otherwise the refresh token would
// keep the user signed in for days and the idle timeout would mean nothing.
func TestRefreshDoesNotReviveAnIdledOutSession(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "idle-refresh", "wx-idle-refresh")

	// While the session is alive, refreshing works and keeps the same session.
	resp := env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": d.RefreshToken})
	if resp.Status != 200 {
		t.Fatalf("refresh of a live session = %s, want 200", resp)
	}
	var refreshed loginData
	resp.Decode(t, &refreshed)
	if sessionKey(t, env, refreshed.AccessToken) != sessionKey(t, env, d.AccessToken) {
		t.Errorf("a refresh must stay in the same session")
	}

	// After the session idled out, the same refresh token is refused.
	if err := env.Redis.Del(t.Context(), sessionKey(t, env, d.AccessToken)).Err(); err != nil {
		t.Fatal(err)
	}
	if resp := env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": d.RefreshToken}); resp.Status != 401 {
		t.Errorf("refresh after the session idled out = %s, want 401", resp)
	}
	if n := env.Redis.Exists(t.Context(), sessionKey(t, env, d.AccessToken)).Val(); n != 0 {
		t.Errorf("a refused refresh must not recreate the session")
	}
}

// Logging out ends the session, whichever token carried it.
func TestLogoutEndsTheSession(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "idle-logout", "wx-idle-logout")

	if resp := env.DoWithToken(t, d.AccessToken, "POST", "/api/auth/logout"); resp.Status != 204 && resp.Status != 200 {
		t.Fatalf("logout = %s", resp)
	}
	if resp := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me/permissions"); resp.Status != 401 {
		t.Errorf("request after logout = %s, want 401", resp)
	}
	if resp := env.Do(t, testutil.Anonymous, "POST", "/api/auth/refresh", map[string]any{"refresh_token": d.RefreshToken}); resp.Status != 401 {
		t.Errorf("refresh after logout = %s, want 401", resp)
	}
}

// ---- profile of the development mock user ----

// The mock admin has no row in users. Its profile used to be a 500 that broke the
// settings page in development; it now gets an empty profile. Anyone else whose
// account is missing gets a 404, never a 500.
func TestProfileOfTheMockUserIsEmptyNotAnError(t *testing.T) {
	env := testutil.New(t)
	resp := env.Do(t, testutil.Admin, "GET", "/api/auth/me/profile", nil)
	if resp.Status != 200 {
		t.Fatalf("mock profile = %s, want 200", resp)
	}
	var p struct {
		ID        string  `json:"id"`
		WeComUser *string `json:"wecom_user_id"`
		AuthType  string  `json:"auth_type"`
	}
	resp.Decode(t, &p)
	if p.ID != "dev_user" || p.WeComUser != nil || p.AuthType != "mock" {
		t.Errorf("mock profile = %+v, want an empty dev_user profile with nothing bound", p)
	}
}

func TestProfileOfAMissingAccountIsNotFound(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "vanishing", "wx-vanishing") // a real login, so the token exists
	env.Exec(t, `DELETE FROM users WHERE id = 'vanishing'`)

	resp := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me/profile")
	if resp.Status != 404 {
		t.Fatalf("profile of a missing account = %s, want 404 (it used to be a 500)", resp)
	}
}

// The login page asks the server whether mock login exists instead of guessing from
// how the frontend was built.
func TestLoginOptionsAreSignedOutAndSecretFree(t *testing.T) {
	env := testutil.New(t)
	resp := env.Do(t, testutil.Anonymous, "GET", "/api/auth/login-options", nil)
	if resp.Status != 200 {
		t.Fatalf("login-options = %s, want 200 without signing in", resp)
	}
	var o map[string]any
	resp.Decode(t, &o)
	if v, ok := o["mock_login"].(bool); !ok || !v {
		t.Errorf("mock_login = %v, want true in the development test environment", o["mock_login"])
	}
	if len(o) != 1 {
		t.Errorf("login-options exposes %v, want only mock_login", o)
	}
}
