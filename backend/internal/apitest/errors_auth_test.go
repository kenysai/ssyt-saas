//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
)

// expiredAccessToken is a correctly signed access token whose lifetime is over.
func expiredAccessToken(t *testing.T, userID string) string {
	t.Helper()
	past := time.Now().Add(-3 * time.Hour)
	claims := &auth.JWTClaims{
		UserID: userID, Name: userID, Roles: []string{"t_full"}, TokenType: "access", TokenID: "expired-token",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt: jwt.NewNumericDate(past), NotBefore: jwt.NewNumericDate(past), ExpiresAt: jwt.NewNumericDate(past.Add(time.Hour)),
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("test-jwt-secret"))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestAuthenticationErrorCodes(t *testing.T) {
	env := testutil.New(t)
	d := loginAs(t, env, "codes-session", "wx-codes-session")
	if err := env.Redis.Del(t.Context(), sessionKey(t, env, d.AccessToken)).Err(); err != nil {
		t.Fatal(err)
	}
	env.CreateUser(t, "t-noroles", 0)

	cases := []struct {
		name   string
		resp   *testutil.Resp
		status int
		code   string
	}{
		{"no token", env.Do(t, testutil.Anonymous, "GET", "/api/auth/me", nil), 401, "UNAUTHORIZED"},
		{"a token that is not one", env.Do(t, testutil.Token("not-a-real-token"), "GET", "/api/auth/me", nil), 401, "INVALID_TOKEN"},
		{"an expired token", env.Do(t, testutil.Token(expiredAccessToken(t, "t-full")), "GET", "/api/auth/me", nil), 401, "TOKEN_EXPIRED"},
		{"a session that idled out", env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me"), 401, "SESSION_EXPIRED"},
		{"a mock role that does not exist", env.Do(t, testutil.Token("mock-dev-token:no_such_role"), "GET", "/api/auth/me", nil), 401, "AUTH_MOCK_ROLE_INVALID"},
		{"an account without roles", env.Do(t, testutil.User("t-noroles"), "GET", "/api/users", nil), 401, "AUTH_NO_ROLES"},
		{"not an admin", env.Do(t, testutil.User("t-full"), "GET", "/api/users", nil), 403, "FORBIDDEN"},
		{"no permission", env.Do(t, testutil.User("t-none"), "POST", "/api/companies", map[string]any{}), 403, "FORBIDDEN"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantErr(t, c.resp, c.status, c.code) })
	}
}

func TestSignInErrorCodes(t *testing.T) {
	env := testutil.New(t)
	passwordUser(t, env, "codes-pw", "Passw0rd!")
	d := loginAs(t, env, "codes-refresh", "wx-codes-refresh")
	env.WeComLoginCode("code-unbound", "wx-nobody-has-this")
	if err := env.Redis.Del(t.Context(), sessionKey(t, env, d.AccessToken)).Err(); err != nil {
		t.Fatal(err)
	}

	runCoded(t, env, []coded{
		{name: "password sign-in without a username", id: testutil.Anonymous, method: "POST", path: "/api/auth/login/local", body: map[string]any{"password": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "username"}},
		{name: "password sign-in not JSON", id: testutil.Anonymous, method: "POST", path: "/api/auth/login/local", body: "{", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "wrong password", id: testutil.Anonymous, method: "POST", path: "/api/auth/login/local", body: map[string]any{"username": "codes-pw", "password": "Wrong1234"},
			status: 401, code: "INVALID_CREDENTIALS"},
		{name: "unknown user", id: testutil.Anonymous, method: "POST", path: "/api/auth/login/local", body: map[string]any{"username": "nobody-at-all", "password": "Wrong1234"},
			status: 401, code: "INVALID_CREDENTIALS"},
		{name: "WeCom sign-in without a code", id: testutil.Anonymous, method: "POST", path: "/api/auth/login", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "code"}},
		{name: "WeCom identity bound to nobody", id: testutil.Anonymous, method: "POST", path: "/api/auth/login", body: map[string]any{"code": "code-unbound", "type": "qr"},
			status: 401, code: "AUTH_WECOM_NOT_BOUND"},
		{name: "refresh without a token", id: testutil.Anonymous, method: "POST", path: "/api/auth/refresh", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "refresh_token"}},
		{name: "refresh with garbage", id: testutil.Anonymous, method: "POST", path: "/api/auth/refresh", body: map[string]any{"refresh_token": "garbage"},
			status: 401, code: "INVALID_TOKEN"},
		{name: "refresh of a session that idled out", id: testutil.Anonymous, method: "POST", path: "/api/auth/refresh", body: map[string]any{"refresh_token": d.RefreshToken},
			status: 401, code: "SESSION_EXPIRED"},
		{name: "QR URL without a redirect", id: testutil.Anonymous, method: "GET", path: "/api/auth/wecom/qr-url", status: 400, code: "AUTH_REDIRECT_URI_INVALID"},
		{name: "OAuth URL to a foreign site", id: testutil.Anonymous, method: "GET", path: "/api/auth/wecom/oauth-url?redirect_uri=https://evil.example.com/x",
			status: 400, code: "AUTH_REDIRECT_URI_INVALID"},
		{name: "an unknown activation link", id: testutil.Anonymous, method: "GET", path: "/api/auth/activate/not-a-real-link", status: 404, code: "AUTH_INVITATION_INVALID"},
		{name: "passkey sign-in with an unknown challenge", id: testutil.Anonymous, method: "POST", path: "/api/auth/passkey/login/finish",
			body: map[string]any{"challenge": "no-such-challenge", "assertion": map[string]any{"id": "x"}}, status: 401, code: "AUTH_PASSKEY_LOGIN_FAILED"},
	})

	// the refused passkey sign-in says nothing about why (no library or session text)
	r := env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/finish",
		map[string]any{"challenge": "no-such-challenge", "assertion": map[string]any{"id": "x"}})
	noLeak(t, r, "session expired", "not found", "parse")
}

func TestOwnAccountErrorCodes(t *testing.T) {
	env := testutil.New(t)
	passwordUser(t, env, "codes-me", "Passw0rd!")
	me := testutil.User("local_codes-me")
	env.CreateUser(t, "wx-only", 0, "t_full") // signs in with WeCom only
	env.CreateUser(t, "wx-holder", 0, "t_full")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-held' WHERE id = 'wx-holder'`)
	env.WeComLoginCode("code-held", "wx-held")
	env.WeComLoginCode("code-outsider", "")

	runCoded(t, env, []coded{
		{name: "password change without the current one", id: me, method: "PATCH", path: "/api/auth/me/password", body: map[string]any{"new_password": "NewPassw0rd"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "current_password"}},
		{name: "weak new password", id: me, method: "PATCH", path: "/api/auth/me/password", body: map[string]any{"current_password": "Passw0rd!", "new_password": "weak"},
			status: 400, code: "AUTH_WEAK_PASSWORD"},
		{name: "wrong current password", id: me, method: "PATCH", path: "/api/auth/me/password", body: map[string]any{"current_password": "Wrong1234", "new_password": "NewPassw0rd"},
			status: 400, code: "AUTH_CURRENT_PASSWORD_WRONG"},
		{name: "password change of a WeCom-only account", id: testutil.User("wx-only"), method: "PATCH", path: "/api/auth/me/password",
			body: map[string]any{"current_password": "x", "new_password": "NewPassw0rd"}, status: 400, code: "AUTH_NOT_LOCAL_ACCOUNT"},
		{name: "password change of the mock admin, who has no account", method: "PATCH", path: "/api/auth/me/password",
			body: map[string]any{"current_password": "x", "new_password": "NewPassw0rd"}, status: 404, code: "AUTH_USER_NOT_FOUND"},
		{name: "bind WeCom without a code", id: me, method: "POST", path: "/api/auth/me/wecom/bind", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "code"}},
		{name: "bind WeCom with a code WeCom refuses", id: me, method: "POST", path: "/api/auth/me/wecom/bind", body: map[string]any{"code": "code-wecom-rejects"},
			status: 400, code: "AUTH_WECOM_VERIFY_FAILED"},
		{name: "bind someone outside the organization", id: me, method: "POST", path: "/api/auth/me/wecom/bind", body: map[string]any{"code": "code-outsider"},
			status: 400, code: "AUTH_WECOM_USER_NOT_IN_ORG"},
		{name: "bind a WeCom account bound to someone else", id: me, method: "POST", path: "/api/auth/me/wecom/bind", body: map[string]any{"code": "code-held"},
			status: 409, code: "AUTH_WECOM_ALREADY_BOUND"},
		{name: "delete a passkey id that is not a number", id: me, method: "DELETE", path: "/api/auth/passkey/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "finish a passkey registration that never began", id: me, method: "POST", path: "/api/auth/passkey/register/finish",
			body: map[string]any{"name": "x", "credential": map[string]any{}}, status: 400, code: "AUTH_PASSKEY_REGISTER_FAILED"},
	})

	// the refused WeCom verification does not pass on what WeCom said
	r := env.Do(t, me, "POST", "/api/auth/me/wecom/bind", map[string]any{"code": "code-wecom-rejects"})
	noLeak(t, r, "40029", "invalid code", "exchange")
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = 'local_codes-me' AND wecom_user_id IS NULL`); n != 1 {
		t.Error("a refused binding bound the account")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = 'local_codes-me' AND password_hash IS NOT NULL`); n != 1 {
		t.Error("the account lost its password")
	}
}

func TestUserAndRoleErrorCodes(t *testing.T) {
	env := testutil.New(t)
	existing := newPasswordlessAccount(t, env, "codes-taken")
	inactive := newPasswordlessAccount(t, env, "codes-inactive")
	env.Exec(t, `UPDATE users SET status = 'inactive' WHERE id = $1`, inactive)
	env.CreateUser(t, "wx-existing", 0)
	selfAdmin := env.CreateUser(t, "codes-admin", 0, "admin")
	systemRole := env.QueryInt(t, `SELECT id FROM roles WHERE is_system ORDER BY id LIMIT 1`)
	// roles are not reset between tests: a unique code, cleaned up. Created without menu_codes, which used to be a
	// 500 (the column is NOT NULL).
	roleCode := "codes_role_" + time.Now().Format("150405000000")
	t.Cleanup(func() { env.Exec(t, `DELETE FROM roles WHERE code = $1`, roleCode) })
	r := env.Do(t, testutil.Admin, "POST", "/api/roles", map[string]any{"code": roleCode, "name": "角色"})
	want(t, r, 201)
	role := idOf(r.Map(t))
	roles := "/api/roles/" + itoa(role)
	usersBefore := env.QueryInt(t, `SELECT count(*) FROM users`)

	runCoded(t, env, []coded{
		{name: "create without a username", method: "POST", path: "/api/users", body: map[string]any{"name": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "username"}},
		{name: "create with a weak password", method: "POST", path: "/api/users", body: map[string]any{"username": "codes-weak", "name": "x", "password": "weak"},
			status: 400, code: "AUTH_WEAK_PASSWORD"},
		{name: "username taken", method: "POST", path: "/api/users", body: map[string]any{"username": "codes-taken", "name": "x"}, status: 409, code: "AUTH_USERNAME_TAKEN"},
		{name: "WeCom user exists", method: "POST", path: "/api/users", body: map[string]any{"id": "wx-existing", "name": "x"}, status: 409, code: "AUTH_USER_EXISTS"},
		{name: "get unknown user", method: "GET", path: "/api/users/nobody", status: 404, code: "AUTH_USER_NOT_FOUND"},
		{name: "update unknown user", method: "PUT", path: "/api/users/nobody", body: map[string]any{"name": "x"}, status: 404, code: "AUTH_USER_NOT_FOUND"},
		{name: "update to a status that does not exist", method: "PUT", path: "/api/users/" + existing, body: map[string]any{"status": "asleep"},
			status: 400, code: "AUTH_INVALID_USER_STATUS"},
		{name: "reset to a weak password", method: "PUT", path: "/api/users/" + existing, body: map[string]any{"password": "weak"}, status: 400, code: "AUTH_WEAK_PASSWORD"},
		{name: "delete unknown user", method: "DELETE", path: "/api/users/nobody", status: 404, code: "AUTH_USER_NOT_FOUND"},
		{name: "delete yourself", id: selfAdmin, method: "DELETE", path: "/api/users/codes-admin", status: 403, code: "AUTH_CANNOT_DELETE_SELF"},
		{name: "roles of an unknown user", method: "PUT", path: "/api/users/nobody/roles", body: map[string]any{"role_ids": []int{role}}, status: 404, code: "AUTH_USER_NOT_FOUND"},
		{name: "a role that does not exist", method: "PUT", path: "/api/users/" + existing + "/roles", body: map[string]any{"role_ids": []int{role, 999999}},
			status: 400, code: "AUTH_ASSIGNED_ROLE_NOT_FOUND", details: map[string]any{"id": float64(999999)}},
		{name: "roles as text", method: "PUT", path: "/api/users/" + existing + "/roles", body: map[string]any{"role_ids": "admin"},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "role_ids"}},
		{name: "link for an unknown user", method: "POST", path: "/api/users/nobody/invitation", status: 404, code: "AUTH_USER_NOT_FOUND"},
		{name: "link for an inactive account", method: "POST", path: "/api/users/" + inactive + "/invitation", status: 400, code: "AUTH_USER_NOT_ACTIVE"},

		{name: "role id not a number", method: "GET", path: "/api/roles/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown role", method: "GET", path: "/api/roles/999999", status: 404, code: "AUTH_ROLE_NOT_FOUND"},
		{name: "create a role without a code", method: "POST", path: "/api/roles", body: map[string]any{"name": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "code"}},
		{name: "create a role without a name", method: "POST", path: "/api/roles", body: map[string]any{"code": "codes_noname"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "role code taken", method: "POST", path: "/api/roles", body: map[string]any{"code": roleCode, "name": "x"}, status: 409, code: "AUTH_ROLE_CODE_TAKEN"},
		{name: "data scope", method: "POST", path: "/api/roles", body: map[string]any{"code": "codes_scope", "name": "x", "data_scope": "planet"},
			status: 400, code: "AUTH_INVALID_DATA_SCOPE"},
		{name: "recruitment data scope", method: "PUT", path: roles, body: map[string]any{"recruit_data_scope": "planet"}, status: 400, code: "AUTH_INVALID_RECRUIT_DATA_SCOPE"},
		{name: "unknown menu", method: "PUT", path: roles, body: map[string]any{"menu_codes": []string{"menu:nope"}},
			status: 400, code: "AUTH_UNKNOWN_MENU", details: map[string]any{"menu": "menu:nope"}},
		{name: "update unknown role", method: "PUT", path: "/api/roles/999999", body: map[string]any{"name": "x"}, status: 404, code: "AUTH_ROLE_NOT_FOUND"},
		{name: "delete unknown role", method: "DELETE", path: "/api/roles/999999", status: 404, code: "AUTH_ROLE_NOT_FOUND"},
		{name: "delete a system role", method: "DELETE", path: "/api/roles/" + itoa(systemRole), status: 403, code: "AUTH_SYSTEM_ROLE"},
		{name: "permissions of an unknown role", method: "GET", path: "/api/roles/999999/permissions", status: 404, code: "AUTH_ROLE_NOT_FOUND"},
		{name: "set permissions of an unknown role", method: "PUT", path: "/api/roles/999999/permissions", body: map[string]any{"permission_codes": []string{}},
			status: 404, code: "AUTH_ROLE_NOT_FOUND"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM users`); n != usersBefore {
		t.Errorf("refused requests wrote users: %d, want %d", n, usersBefore)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = 'codes-admin' AND deleted_at IS NULL`); n != 1 {
		t.Error("an admin deleted themself")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_roles WHERE user_id = $1`, existing); n != 0 {
		t.Error("a refused role assignment assigned roles")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM roles WHERE code IN ('codes_noname', 'codes_scope')`); n != 0 {
		t.Error("a refused role was created")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM roles WHERE id = $1 AND data_scope <> 'planet' AND recruit_data_scope <> 'planet'`, role); n != 1 {
		t.Error("a refused update changed the role")
	}
}
