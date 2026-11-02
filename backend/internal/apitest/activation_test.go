//go:build integration

package apitest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/testutil"
)

type invitationResp struct {
	URL       string `json:"url"`
	Path      string `json:"path"`
	ExpiresAt string `json:"expires_at"`
}

func tokenOf(path string) string { return strings.TrimPrefix(path, "/activate/") }

// newPasswordlessAccount creates an account the way the users page does now: no password.
func newPasswordlessAccount(t *testing.T, env *testutil.Env, username string) string {
	t.Helper()
	resp := env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"username": username, "name": "新人 " + username})
	if resp.Status != 201 {
		t.Fatalf("create account without a password = %s, want 201", resp)
	}
	return "local_" + username
}

func invite(t *testing.T, env *testutil.Env, userID string) invitationResp {
	t.Helper()
	resp := env.Do(t, testutil.Admin, "POST", "/api/users/"+userID+"/invitation", nil)
	if resp.Status != 201 {
		t.Fatalf("invitation = %s, want 201", resp)
	}
	var inv invitationResp
	resp.Decode(t, &inv)
	return inv
}

// An account has no password: it is created with none, and nothing sets one afterwards.
func TestAnAccountHasNoPassword(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "newbie")
	noHash := func(id string) bool {
		return env.QueryInt(t, `SELECT count(*) FROM users WHERE id = $1 AND (password_hash IS NULL OR password_hash = '')`, id) == 1
	}
	if !noHash(id) {
		t.Fatal("the account should have no password hash")
	}

	// a password sent along is not kept, neither when creating nor when editing
	r := env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"username": "sneaky", "name": "x", "password": "Str0ngPassw0rd"})
	want(t, r, 201)
	if !noHash("local_sneaky") {
		t.Error("a password sent when creating an account was stored")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/users/"+id, map[string]any{"name": "renamed", "password": "Str0ngPassw0rd"}), 200)
	if !noHash(id) {
		t.Error("a password sent when editing an account was stored")
	}
}

// Signing in with a password, and changing one, are gone: the routes do not exist.
func TestThereIsNoPasswordSignInAndNoPasswordChange(t *testing.T) {
	env := testutil.New(t)
	newPasswordlessAccount(t, env, "gone")
	wantErr(t, env.Do(t, testutil.Anonymous, "POST", "/api/auth/login/local", map[string]any{"username": "gone", "password": "Str0ngPassw0rd"}), 404, "ROUTE_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.User("local_gone"), "PATCH", "/api/auth/me/password",
		map[string]any{"current_password": "Str0ngPassw0rd", "new_password": "Str0ngPassw0rd2"}), 404, "ROUTE_NOT_FOUND")
}

// Only an administrator can issue a link, and what is stored is a hash, not the token.
func TestOnlyAnAdminCanIssueALinkAndOnlyItsHashIsStored(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "linked")

	env.CreateUser(t, "plain", 0, "t_full")
	if resp := env.Do(t, testutil.User("plain"), "POST", "/api/users/"+id+"/invitation", nil); resp.Status != 403 {
		t.Errorf("a non-admin issuing a link = %s, want 403", resp)
	}
	if resp := env.Do(t, testutil.Anonymous, "POST", "/api/users/"+id+"/invitation", nil); resp.Status != 401 {
		t.Errorf("an anonymous caller issuing a link = %s, want 401", resp)
	}

	inv := invite(t, env, id)
	token := tokenOf(inv.Path)
	if len(token) < 40 {
		t.Errorf("token %q is too short to be unguessable", token)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE encode(token_hash, 'escape') = $1`, token); n != 0 {
		t.Errorf("the plaintext token is stored")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE user_id = $1 AND octet_length(token_hash) = 32 AND used_at IS NULL`, id); n != 1 {
		t.Errorf("expected one unused invitation holding a 32-byte hash")
	}
	if !strings.HasSuffix(inv.URL, inv.Path) || !strings.HasPrefix(inv.URL, "http") {
		t.Errorf("url %q should be an absolute link ending in %q", inv.URL, inv.Path)
	}
}

// The preview tells the page whom the link is for. Every unusable link looks the same
// from outside: unknown, expired, revoked and used are one answer.
func TestEveryUnusableLinkGetsTheSameAnswer(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "probe")
	good := tokenOf(invite(t, env, id).Path)

	preview := func(token string) *testutil.Resp {
		return env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/"+token, nil)
	}
	if resp := preview(good); resp.Status != 200 || !strings.Contains(string(resp.Body), "新人 probe") {
		t.Fatalf("preview of a good link = %s", resp)
	}

	unknown := preview("not-a-real-token")
	if unknown.Status != 404 {
		t.Fatalf("unknown token = %s, want 404", unknown)
	}

	// expired
	expired := tokenOf(invite(t, env, id).Path)
	env.Exec(t, `UPDATE user_invitations SET expires_at = NOW() - interval '1 minute' WHERE revoked_at IS NULL AND used_at IS NULL`)
	// used
	id2 := newPasswordlessAccount(t, env, "probe2")
	used := tokenOf(invite(t, env, id2).Path)
	env.Exec(t, `UPDATE user_invitations SET used_at = NOW() WHERE user_id = $1`, id2)
	// account disabled after the link was issued
	id3 := newPasswordlessAccount(t, env, "probe3")
	disabled := tokenOf(invite(t, env, id3).Path)
	env.Exec(t, `UPDATE users SET status = 'inactive' WHERE id = $1`, id3)

	for name, tok := range map[string]string{"expired": expired, "used": used, "disabled account": disabled} {
		got := preview(tok)
		if got.Status != unknown.Status || string(got.Body) != string(unknown.Body) {
			t.Errorf("%s link answers %s, but an unknown link answers %s: the difference lets someone probe tokens", name, got, unknown)
		}
	}
}

// Issuing a new link revokes the old one: resending is how a lost link is replaced.
func TestANewLinkRevokesTheOldOne(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "resend")
	first := tokenOf(invite(t, env, id).Path)
	second := tokenOf(invite(t, env, id).Path)

	if resp := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/"+first, nil); resp.Status != 404 {
		t.Errorf("the replaced link = %s, want 404", resp)
	}
	if resp := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/"+second, nil); resp.Status != 200 {
		t.Errorf("the newest link = %s, want 200", resp)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL`, id); n != 1 {
		t.Errorf("active links = %d, want exactly 1", n)
	}
}

// The service-level guarantees the HTTP layer relies on.
func TestRedeemSucceedsForExactlyOneCaller(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "once")
	svc := auth.NewInvitationService(env.Pool)
	token, _, err := svc.Create(t.Context(), id, "test")
	if err != nil {
		t.Fatal(err)
	}

	const racers = 8
	results := make(chan error, racers)
	for i := 0; i < racers; i++ {
		go func() { _, e := svc.Redeem(t.Context(), token); results <- e }()
	}
	ok := 0
	for i := 0; i < racers; i++ {
		if e := <-results; e == nil {
			ok++
		} else if e != auth.ErrInvitationInvalid {
			t.Errorf("a losing redeem failed with %v, want the generic invalid-link error", e)
		}
	}
	if ok != 1 {
		t.Errorf("%d callers redeemed the same link, want exactly 1", ok)
	}
}

func TestAFailedActivationReleasesTheLink(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "retry")
	svc := auth.NewInvitationService(env.Pool)
	token, _, err := svc.Create(t.Context(), id, "test")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := svc.Redeem(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lookup(t.Context(), token); err == nil {
		t.Fatalf("a claimed link must not look up as usable")
	}
	if err := svc.Release(t.Context(), inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lookup(t.Context(), token); err != nil {
		t.Errorf("a released link must be usable again: %v", err)
	}

	// A revoked link is never released back into use.
	if err := svc.RevokeAll(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := svc.Release(t.Context(), inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lookup(t.Context(), token); err == nil {
		t.Errorf("a revoked link must stay unusable even if released")
	}
}

func TestALinkExpiresAfterItsLifetime(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "expiry")
	svc := auth.NewInvitationService(env.Pool)
	_, expires, err := svc.Create(t.Context(), id, "test")
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(expires); d < 71*time.Hour || d > 73*time.Hour {
		t.Errorf("link lifetime = %v, want about 72h", d)
	}
}

func TestNoLinkForAMissingOrDisabledAccount(t *testing.T) {
	env := testutil.New(t)
	if resp := env.Do(t, testutil.Admin, "POST", "/api/users/nobody/invitation", nil); resp.Status != 404 {
		t.Errorf("link for a missing account = %s, want 404", resp)
	}
	id := newPasswordlessAccount(t, env, "off")
	env.Exec(t, `UPDATE users SET status = 'inactive' WHERE id = $1`, id)
	if resp := env.Do(t, testutil.Admin, "POST", "/api/users/"+id+"/invitation", nil); resp.Status != 400 {
		t.Errorf("link for a disabled account = %s, want 400", resp)
	}
}

// ---- the full ceremony with a software authenticator ----

const testRPID, testOrigin = "localhost", "http://localhost:35173"

// activate runs the registration the browser would: begin, answer with the
// authenticator, finish. It returns the finish response.
func activate(t *testing.T, env *testutil.Env, token string, auth *testutil.SoftAuthenticator) *testutil.Resp {
	t.Helper()
	begin := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/begin", nil)
	if begin.Status != 200 {
		t.Fatalf("begin = %s", begin)
	}
	var options json.RawMessage
	begin.Decode(t, &options)
	cred := auth.Register(t, options)
	return env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/finish",
		map[string]any{"name": "Test device", "credential": json.RawMessage(cred)})
}

func TestActivatingAnAccountRegistersAPasskeyAndSignsIn(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "joiner")
	env.Exec(t, `INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE code = 'hr'`, id)
	token := tokenOf(invite(t, env, id).Path)

	device := testutil.NewSoftAuthenticator(t, testRPID, testOrigin)
	resp := activate(t, env, token, device)
	if resp.Status != 200 {
		t.Fatalf("finish = %s, want 200", resp)
	}
	var d loginData
	resp.Decode(t, &d)
	if d.User.UserID != id || !contains(d.User.Roles, "hr") {
		t.Errorf("signed in as %+v, want %s with the hr role", d.User, id)
	}
	if d.AccessToken == "" || d.RefreshToken == "" {
		t.Fatalf("no tokens issued")
	}
	if me := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me"); me.Status != 200 {
		t.Errorf("the issued token does not work: %s", me)
	}

	// The Passkey is stored for that account, and the link is used up.
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 1 {
		t.Errorf("passkeys stored = %d, want 1", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE user_id = $1 AND used_at IS NOT NULL`, id); n != 1 {
		t.Errorf("the link should be marked used")
	}
	if again := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/"+token, nil); again.Status != 404 {
		t.Errorf("a used link still previews: %s", again)
	}
	// The account still has no password.
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = $1 AND (password_hash IS NULL OR password_hash = '')`, id); n != 1 {
		t.Errorf("activation must not create a password")
	}

	// From now on the person signs in with the Passkey alone.
	loginBegin := env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/begin", nil)
	if loginBegin.Status != 200 {
		t.Fatalf("passkey login begin = %s", loginBegin)
	}
	var lb struct {
		Challenge string          `json:"challenge"`
		Options   json.RawMessage `json:"options"`
	}
	loginBegin.Decode(t, &lb)
	var opts struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	_ = json.Unmarshal(lb.Options, &opts)
	assertion := device.Assert(t, opts.PublicKey.Challenge, []byte(id))
	finish := env.Do(t, testutil.Anonymous, "POST", "/api/auth/passkey/login/finish",
		map[string]any{"challenge": lb.Challenge, "assertion": json.RawMessage(assertion)})
	if finish.Status != 200 {
		t.Fatalf("signing in with the new Passkey = %s, want 200", finish)
	}
	var in loginData
	finish.Decode(t, &in)
	if in.User.UserID != id {
		t.Errorf("Passkey sign-in as %q, want %q", in.User.UserID, id)
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// A failed attempt (the prompt was cancelled, the device refused) must not burn the link.
func TestAFailedAttemptLeavesTheLinkUsable(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "flaky")
	token := tokenOf(invite(t, env, id).Path)

	begin := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/begin", nil)
	if begin.Status != 200 {
		t.Fatalf("begin = %s", begin)
	}
	bad := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/finish",
		map[string]any{"name": "x", "credential": map[string]any{"id": "nonsense"}})
	if bad.Status == 200 {
		t.Fatalf("a garbage credential was accepted: %s", bad)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 0 {
		t.Errorf("a failed attempt stored a passkey")
	}
	// The same link still works with a good device.
	resp := activate(t, env, token, testutil.NewSoftAuthenticator(t, testRPID, testOrigin))
	if resp.Status != 200 {
		t.Errorf("retry with the same link = %s, want 200", resp)
	}
}

// Two people holding the same link cannot both register: exactly one device wins.
func TestTwoDevicesCannotBothUseOneLink(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "shared")
	token := tokenOf(invite(t, env, id).Path)

	first := activate(t, env, token, testutil.NewSoftAuthenticator(t, testRPID, testOrigin))
	if first.Status != 200 {
		t.Fatalf("first device = %s", first)
	}
	second := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/begin", nil)
	if second.Status != 404 {
		t.Errorf("a second device starting with the used link = %s, want 404", second)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 1 {
		t.Errorf("passkeys = %d, want exactly the first device's", n)
	}
}

// A disabled account's link stops working even though it has not expired.
func TestDisablingTheAccountKillsItsLink(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "fired")
	token := tokenOf(invite(t, env, id).Path)
	env.Exec(t, `UPDATE users SET status = 'inactive' WHERE id = $1`, id)

	if resp := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/begin", nil); resp.Status != 404 {
		t.Errorf("begin for a disabled account = %s, want 404", resp)
	}
}

// The users page shows how many Passkeys each account has, so the move away from
// passwords can be followed without reading the database.
func TestTheUserListShowsHowManyPasskeysEachAccountHas(t *testing.T) {
	env := testutil.New(t)
	none := newPasswordlessAccount(t, env, "no-device")
	one := newPasswordlessAccount(t, env, "one-device")
	two := newPasswordlessAccount(t, env, "two-devices")

	if resp := activate(t, env, tokenOf(invite(t, env, one).Path), testutil.NewSoftAuthenticator(t, testRPID, testOrigin)); resp.Status != 200 {
		t.Fatalf("activate one = %s", resp)
	}
	for i := 0; i < 2; i++ {
		if resp := activate(t, env, tokenOf(invite(t, env, two).Path), testutil.NewSoftAuthenticator(t, testRPID, testOrigin)); resp.Status != 200 {
			t.Fatalf("activate two (device %d) = %s", i+1, resp)
		}
	}

	resp := env.Do(t, testutil.Admin, "GET", "/api/users?page_size=100", nil)
	if resp.Status != 200 {
		t.Fatalf("list users = %s", resp)
	}
	var list struct {
		Items []struct {
			ID           string `json:"id"`
			PasskeyCount *int   `json:"passkey_count"`
		} `json:"items"`
	}
	resp.Decode(t, &list)
	got := map[string]int{}
	for _, u := range list.Items {
		if u.PasskeyCount == nil {
			t.Fatalf("user %s has no passkey_count in the list (a 0 must still be sent)", u.ID)
		}
		got[u.ID] = *u.PasskeyCount
	}
	for id, want := range map[string]int{none: 0, one: 1, two: 2} {
		if got[id] != want {
			t.Errorf("%s: passkey_count = %d, want %d", id, got[id], want)
		}
	}
}

// The activation endpoints are rate limited per IP, and every test comes from one IP. The
// test environment must clear the counters between tests, or a test fails with 429 only
// because enough tests ran before it.
func TestRateLimitCountersDoNotLeakBetweenTests(t *testing.T) {
	env := testutil.New(t)
	// use far more calls than the limit allows in one minute
	for i := 0; i < 40; i++ {
		env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/not-a-real-token", nil)
	}
	if resp := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/not-a-real-token", nil); resp.Status != 429 {
		t.Fatalf("after 40 calls the limiter should be refusing, got %s", resp)
	}

	env = testutil.New(t) // the next test starts from a clean slate
	if resp := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/not-a-real-token", nil); resp.Status != 404 {
		t.Errorf("a new test inherited the previous test's rate-limit counter: %s", resp)
	}
}

// The name of the Passkey is held in a VARCHAR(100): a longer one is refused with REQUEST_FIELD_TOO_LONG before the
// link is redeemed (it used to fail the save and be reported as a failed registration), so the same link and the
// same ceremony still work with a shorter name. The same for a Passkey added in the personal settings.
func TestAPasskeyNameLongerThanItsColumnIsRefusedAndTheLinkStillWorks(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "longname")
	token := tokenOf(invite(t, env, id).Path)
	device := testutil.NewSoftAuthenticator(t, testRPID, testOrigin)

	begin := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/begin", nil)
	want(t, begin, 200)
	var options json.RawMessage
	begin.Decode(t, &options)
	cred := json.RawMessage(device.Register(t, options))
	finish := func(name string) *testutil.Resp {
		return env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/finish", map[string]any{"name": name, "credential": cred})
	}
	r := finish(strings.Repeat("长", 101))
	wantErr(t, r, 400, "REQUEST_FIELD_TOO_LONG")
	if d := errDetails(t, r); d["field"] != "name" || d["max"] != float64(100) {
		t.Fatalf("details %v", d)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 0 {
		t.Fatal("a passkey was stored")
	}
	want(t, finish(strings.Repeat("长", 100)), 200)

	// a signed-in user adding a Passkey
	user := env.CreateUser(t, "pk-long", 0, "t_full")
	wantErr(t, env.Do(t, user, "POST", "/api/auth/passkey/register/finish",
		map[string]any{"name": strings.Repeat("长", 101), "credential": map[string]any{}}), 400, "REQUEST_FIELD_TOO_LONG")
}

// A device that cannot hold a Passkey (Windows 7/8.1, a Huawei phone without Google services, an
// old embedded browser) still activates: the link is spent binding the holder's WeCom identity,
// and from then on WeCom is how that account signs in, from any browser.
func TestActivatingWithWeComBindsTheAccountAndSignsIn(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "nomac")
	env.Exec(t, `INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE code = 'hr'`, id)
	token := tokenOf(invite(t, env, id).Path)
	env.WeComLoginCode("code-nomac", "wx-nomac")

	resp := env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/wecom",
		map[string]any{"code": "code-nomac", "type": "qr"})
	if resp.Status != 200 {
		t.Fatalf("activate with WeCom = %s, want 200", resp)
	}
	var d loginData
	resp.Decode(t, &d)
	if d.User.UserID != id || !contains(d.User.Roles, "hr") {
		t.Errorf("signed in as %+v, want %s with the hr role", d.User, id)
	}
	if me := env.DoWithToken(t, d.AccessToken, "GET", "/api/auth/me"); me.Status != 200 {
		t.Errorf("the issued token does not work: %s", me)
	}

	// The identity is bound instead of a Passkey being made, and the link is used up.
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = $1 AND wecom_user_id = 'wx-nomac'`, id); n != 1 {
		t.Errorf("the WeCom identity was not bound to the account")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 0 {
		t.Errorf("activating with WeCom must not register a Passkey")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE user_id = $1 AND used_at IS NOT NULL`, id); n != 1 {
		t.Errorf("the link should be marked used")
	}
	if again := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/"+token, nil); again.Status != 404 {
		t.Errorf("a used link still previews: %s", again)
	}

	// From now on the person signs in with WeCom on any device, without a Passkey.
	if r := wecomLogin(t, env, "qr", "code-nomac"); r.Status != 200 {
		t.Errorf("WeCom sign-in after activation = %s, want 200", r)
	}
}

// Everything that cannot be bound leaves the link usable: a code WeCom rejects, a person outside
// the enterprise, and an identity already bound to someone else. The holder can then retry with
// the right account, or register a Passkey after all.
func TestAFailedWeComActivationLeavesTheLinkUsable(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "retry-wecom")
	token := tokenOf(invite(t, env, id).Path)
	activateWeCom := func(code string) *testutil.Resp {
		return env.Do(t, testutil.Anonymous, "POST", "/api/auth/activate/"+token+"/wecom",
			map[string]any{"code": code, "type": "qr"})
	}

	// a code WeCom does not know (expired, already used, mistyped)
	wantErr(t, activateWeCom("code-nonsense"), 401, "AUTH_WECOM_CODE_INVALID")

	// a valid code for someone who is not in the enterprise
	env.WeComLoginCode("code-outside", "")
	wantErr(t, activateWeCom("code-outside"), 400, "AUTH_WECOM_USER_NOT_IN_ORG")

	// an identity that already belongs to another active account
	other := newPasswordlessAccount(t, env, "has-identity")
	env.Exec(t, `UPDATE users SET wecom_user_id = 'wx-taken' WHERE id = $1`, other)
	env.WeComLoginCode("code-taken", "wx-taken")
	wantErr(t, activateWeCom("code-taken"), 409, "AUTH_WECOM_ALREADY_BOUND")

	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = $1 AND wecom_user_id IS NULL`, id); n != 1 {
		t.Errorf("a failed attempt bound an identity")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM user_invitations WHERE user_id = $1 AND used_at IS NOT NULL`, id); n != 0 {
		t.Errorf("a failed attempt spent the link")
	}
	if r := env.Do(t, testutil.Anonymous, "GET", "/api/auth/activate/"+token, nil); r.Status != 200 {
		t.Errorf("the link stopped previewing after a failed attempt: %s", r)
	}

	// The same link still works with the holder's own identity.
	env.WeComLoginCode("code-mine", "wx-mine")
	if r := activateWeCom("code-mine"); r.Status != 200 {
		t.Errorf("retry with the same link = %s, want 200", r)
	}
}
