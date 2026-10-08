//go:build integration

package apitest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/testutil"
)

func provisioner(env *testutil.Env) *auth.Provisioner {
	return auth.NewProvisioner(env.Pool, auth.NewInvitationService(env.Pool))
}

// The test environment ships administrators; a fresh install has none.
func emptyInstall(t *testing.T, env *testutil.Env) {
	t.Helper()
	env.Exec(t, `DELETE FROM users`)
}

func TestAFreshInstallGetsAFirstAdministratorWithAnActivationLink(t *testing.T) {
	env := testutil.New(t)
	emptyInstall(t, env)

	id, token, created, err := provisioner(env).EnsureFirstAdmin(t.Context(), "root")
	if err != nil || !created {
		t.Fatalf("EnsureFirstAdmin = %q created=%v err=%v, want a new first administrator", id, created, err)
	}
	if id != "local_root" || len(token) < 40 {
		t.Errorf("account %q, token length %d", id, len(token))
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1 AND r.code = 'admin'`, id); n != 1 {
		t.Errorf("the first administrator must hold the admin role")
	}
	// No credentials at all: nothing to guess, nothing to leak.
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = $1 AND COALESCE(password_hash,'') = '' AND COALESCE(wecom_user_id,'') = ''`, id); n != 1 {
		t.Errorf("the first administrator must start with no password and no binding")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM auth_audit_log WHERE event = 'first_admin.created' AND actor = 'system' AND target_user_id = $1`, id); n != 1 {
		t.Errorf("creating the first administrator must be on record")
	}

	// The printed link is a normal activation link, and it works end to end.
	device := testutil.NewSoftAuthenticator(t, testRPID, testOrigin)
	resp := activate(t, env, token, device)
	if resp.Status != 200 {
		t.Fatalf("activating the first administrator = %s, want 200", resp)
	}
	var d loginData
	resp.Decode(t, &d)
	if d.User.UserID != id || !contains(d.User.Roles, "admin") {
		t.Errorf("signed in as %+v, want %s with the admin role", d.User, id)
	}
	if got := env.DoWithToken(t, d.AccessToken, "GET", "/api/users"); got.Status != 200 {
		t.Errorf("the first administrator cannot manage users: %s", got)
	}
}

// A normal deployment, with administrators already present, must create nothing.
func TestAnInstallThatHasAdministratorsIsLeftAlone(t *testing.T) {
	env := testutil.New(t)
	emptyInstall(t, env)
	env.CreateUser(t, "real-admin", 0, "admin")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-real-admin' WHERE id = 'real-admin'`) // can sign in

	before := env.QueryInt(t, `SELECT count(*) FROM users`)
	_, _, created, err := provisioner(env).EnsureFirstAdmin(t.Context(), "admin")
	if err != nil || created {
		t.Fatalf("EnsureFirstAdmin created=%v err=%v, want nothing to be done", created, err)
	}
	if after := env.QueryInt(t, `SELECT count(*) FROM users`); after != before {
		t.Errorf("users %d -> %d: an install with an administrator must not gain an account", before, after)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations`); n != 0 {
		t.Errorf("no link should be issued, found %d", n)
	}
}

// Restarting before anybody activated must not pile up accounts: one account, newest link only.
func TestRestartingBeforeActivationReusesTheAccountAndReplacesTheLink(t *testing.T) {
	env := testutil.New(t)
	emptyInstall(t, env)
	p := provisioner(env)

	_, first, created, err := p.EnsureFirstAdmin(t.Context(), "root")
	if err != nil || !created {
		t.Fatalf("first start: created=%v err=%v", created, err)
	}
	_, second, created, err := p.EnsureFirstAdmin(t.Context(), "root")
	if err != nil || !created {
		t.Fatalf("second start: created=%v err=%v, want a fresh link because nobody can sign in yet", created, err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users`); n != 1 {
		t.Errorf("accounts after two starts = %d, want 1", n)
	}
	svc := auth.NewInvitationService(env.Pool)
	if _, err := svc.Lookup(t.Context(), first); err == nil {
		t.Errorf("the first start's link must stop working once a newer one exists")
	}
	if _, err := svc.Lookup(t.Context(), second); err != nil {
		t.Errorf("the newest link must work: %v", err)
	}

	// After the administrator activates, the next start has nothing left to do.
	if resp := activate(t, env, second, testutil.NewSoftAuthenticator(t, testRPID, testOrigin)); resp.Status != 200 {
		t.Fatalf("activate = %s", resp)
	}
	if _, _, created, err := p.EnsureFirstAdmin(t.Context(), "root"); err != nil || created {
		t.Errorf("after activation EnsureFirstAdmin created=%v err=%v, want nothing", created, err)
	}
}

// Instances starting together must take turns. The test holds the lock itself: a start
// that does not use it would run straight through, one that does must wait until it is
// released. (Racing goroutines proves nothing, they can happen to run one after another.)
func TestTheFirstAdminStepWaitsForTheLock(t *testing.T) {
	env := testutil.New(t)
	emptyInstall(t, env)
	p := provisioner(env)

	holder, err := env.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(t.Context(), `SELECT pg_advisory_xact_lock($1)`, auth.FirstAdminLockKey); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { _, _, _, err := p.EnsureFirstAdmin(t.Context(), "root"); done <- err }()

	select {
	case err := <-done:
		t.Fatalf("EnsureFirstAdmin finished (err=%v) while another start held the lock: concurrent starts are not serialized", err)
	case <-time.After(500 * time.Millisecond):
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users`); n != 0 {
		t.Fatalf("an account was created while the lock was held")
	}

	if err := holder.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("EnsureFirstAdmin after the lock was released: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("EnsureFirstAdmin did not continue after the lock was released")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users`); n != 1 {
		t.Errorf("accounts = %d, want exactly 1", n)
	}
}

// ---- admin-recover ----

func TestRecoverIssuesALinkAndRecordsIt(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "locked-out")
	// they had a device once
	device := testutil.NewSoftAuthenticator(t, testRPID, testOrigin)
	if resp := activate(t, env, tokenOf(invite(t, env, id).Path), device); resp.Status != 200 {
		t.Fatalf("setup activation = %s", resp)
	}

	gotID, token, removed, err := provisioner(env).Recover(t.Context(), "locked-out", false)
	if err != nil || gotID != id {
		t.Fatalf("Recover = %q err=%v", gotID, err)
	}
	if removed != 0 {
		t.Errorf("removed %d passkeys without being asked to", removed)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 1 {
		t.Errorf("the existing Passkey must be kept by default, found %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM auth_audit_log WHERE event = 'invitation.created' AND actor = 'admin-recover' AND target_user_id = $1`, id); n != 1 {
		t.Errorf("the recovery must be on record")
	}
	// A second device can be added with it; both devices then work.
	if resp := activate(t, env, token, testutil.NewSoftAuthenticator(t, testRPID, testOrigin)); resp.Status != 200 {
		t.Fatalf("activating the recovery link = %s", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 2 {
		t.Errorf("passkeys = %d, want the old and the new device", n)
	}
}

func TestRecoverCanRemoveTheOldPasskeys(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "lost-device")
	if resp := activate(t, env, tokenOf(invite(t, env, id).Path), testutil.NewSoftAuthenticator(t, testRPID, testOrigin)); resp.Status != 200 {
		t.Fatalf("setup activation = %s", resp)
	}

	_, token, removed, err := provisioner(env).Recover(t.Context(), "lost-device", true)
	if err != nil || removed != 1 {
		t.Fatalf("Recover removed=%d err=%v, want 1 removed", removed, err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 0 {
		t.Errorf("the lost device's Passkey must be gone")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM auth_audit_log WHERE event = 'passkeys.revoked' AND actor = 'admin-recover' AND target_user_id = $1`, id); n != 1 {
		t.Errorf("removing Passkeys must be on record")
	}
	if resp := activate(t, env, token, testutil.NewSoftAuthenticator(t, testRPID, testOrigin)); resp.Status != 200 {
		t.Errorf("the new device cannot activate: %s", resp)
	}
}

func TestRecoverRefusesUnknownAndInactiveAccounts(t *testing.T) {
	env := testutil.New(t)
	p := provisioner(env)
	if _, _, _, err := p.Recover(t.Context(), "nobody", false); !errors.Is(err, auth.ErrNoSuchUser) {
		t.Errorf("unknown account: err = %v, want ErrNoSuchUser", err)
	}
	id := newPasswordlessAccount(t, env, "disabled")
	env.Exec(t, `UPDATE users SET status = 'inactive' WHERE id = $1`, id)
	if _, _, _, err := p.Recover(t.Context(), "disabled", false); !errors.Is(err, auth.ErrNoSuchUser) {
		t.Errorf("inactive account: err = %v, want ErrNoSuchUser", err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE user_id = $1`, id); n != 0 {
		t.Errorf("a link was issued for an inactive account")
	}
}

// Every link that is issued is in the audit trail, whoever issued it.
func TestEveryIssuedLinkIsAudited(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "audited")
	invite(t, env, id) // by the signed-in administrator
	if n := env.QueryInt(t, `SELECT count(*) FROM auth_audit_log WHERE event = 'invitation.created' AND target_user_id = $1 AND actor = 'dev_user'`, id); n != 1 {
		t.Errorf("a link issued by an administrator must be on record, with who issued it")
	}
	if strings.Contains(string(mustJSON(t, env, id)), "token") {
		t.Errorf("the audit trail must not hold the token")
	}
}

func mustJSON(t *testing.T, env *testutil.Env, id string) []byte {
	t.Helper()
	var raw []byte
	if err := env.Pool.QueryRow(t.Context(), `SELECT COALESCE(string_agg(detail::text, ''), '')::bytea FROM auth_audit_log WHERE target_user_id = $1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}
