//go:build integration

package apitest

import (
	"strings"
	"testing"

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
