package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/infra/config"
)

// fakeWeCom answers by path and records every call, so a test can assert which credential was used and that the probe
// never creates anyone. A route may answer differently per credential, keyed by the token it was issued.
type fakeWeCom struct {
	answers map[string]func(*http.Request) string
	called  []string
	bodies  []string
	secrets []string // corpsecret of every /gettoken call
}

func newFake(t *testing.T) *fakeWeCom {
	t.Helper()
	f := &fakeWeCom{answers: map[string]func(*http.Request) string{}}
	// One token per secret, so a later route can tell which credential the call carries.
	f.routeFunc("/gettoken", func(r *http.Request) string {
		return `{"errcode":0,"errmsg":"ok","access_token":"tok-` + r.URL.Query().Get("corpsecret") + `","expires_in":7200}`
	})
	return f
}

func (f *fakeWeCom) route(path, answer string) {
	f.routeFunc(path, func(*http.Request) string { return answer })
}

func (f *fakeWeCom) routeFunc(path string, fn func(*http.Request) string) {
	f.answers[path] = fn
}

func (f *fakeWeCom) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.called = append(f.called, strings.TrimPrefix(r.URL.Path, "/"))
		if r.URL.Path == "/gettoken" {
			f.secrets = append(f.secrets, r.URL.Query().Get("corpsecret"))
		}
		if r.Body != nil {
			if b, _ := io.ReadAll(r.Body); len(b) > 0 {
				f.bodies = append(f.bodies, string(b))
			}
		}
		answer, ok := f.answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"errcode":404,"errmsg":"unexpected call"}`))
			return
		}
		_, _ = w.Write([]byte(answer(r)))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (f *fakeWeCom) hit(path string) bool {
	for _, c := range f.called {
		if c == path {
			return true
		}
	}
	return false
}

// answersFor makes the write probe answer `verdict` for the credential whose token ends with `group`; earlier rules
// stay in force, and every other credential gets 60111.
func (f *fakeWeCom) answersFor(group, verdict string) {
	prev := f.answers["/user/update"]
	f.routeFunc("/user/update", func(r *http.Request) string {
		if strings.HasSuffix(r.URL.Query().Get("access_token"), group) {
			return verdict
		}
		if prev != nil {
			return prev(r)
		}
		return `{"errcode":60111,"errmsg":"user not found"}`
	})
}

const (
	deptList = `{"errcode":0,"errmsg":"ok","department":[{"id":1,"name":"Root","parentid":0}]}`
	member   = `{"errcode":0,"errmsg":"ok","userlist":[{"UserId":"zhangsan","name":"张三","department":[1],"main_department":1}]}`
	noMember = `{"errcode":60111,"errmsg":"user not found"}`
)

func runWith(t *testing.T, f *fakeWeCom, wc config.WeComConfig, args ...string) (int, string) {
	t.Helper()
	srv := f.server(t)
	wc.APIBaseURL = srv.URL
	var out, errb bytes.Buffer
	code := run(wc, args, &out, &errb)
	return code, out.String() + errb.String()
}

func runOn(t *testing.T, f *fakeWeCom, args ...string) (int, string) {
	t.Helper()
	return runWith(t, f, config.WeComConfig{CorpID: "corp", Secret: "app-secret-1234", ContactSecret: "contact-secret-5678"}, args...)
}

func readOnlyRoutes(f *fakeWeCom) {
	f.route("/department/list", deptList)
	f.route("/user/list", member)
}

func TestRunChecksBothCredentialsByDefault(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)
	f.answersFor("app-secret-1234", `{"errcode":48002,"errmsg":"api forbidden"}`)

	code, out := runOn(t, f)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (the contact secret can write); output:\n%s", code, out)
	}
	if len(f.secrets) != 2 {
		t.Fatalf("gettoken was called %d times, want once per credential: %v", len(f.secrets), f.secrets)
	}
	for _, want := range []string{"应用 secret", "通讯录同步 secret", "结论：可以推送员工——用 通讯录同步"} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
}

// The 2022 change blocks the address-book sync assistant from reading contact details on a new IP (48009). That is not
// a write failure: the probe must go on and report write permission on its own.
func TestReadRefusalDoesNotStopTheWriteProbe(t *testing.T) {
	f := newFake(t)
	f.route("/department/list", `{"errcode":48009,"errmsg":"api forbidden for contact assistant"}`)
	f.answersFor("contact-secret-5678", `{"errcode":60111,"errmsg":"user not found"}`)

	code, out := runOn(t, f, "-credential", "contact")
	if code != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", code, out)
	}
	if !f.hit("user/update") {
		t.Errorf("the write probe must run even when reads are refused")
	}
	if !strings.Contains(out, "新增 IP") || !strings.Contains(out, "写权限        ✓") {
		t.Errorf("output should separate the read refusal from the write permission:\n%s", out)
	}
}

func TestRunFailsWhenNeitherCredentialCanWrite(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)
	f.answersFor("app-secret-1234", `{"errcode":48002,"errmsg":"api forbidden"}`)
	f.answersFor("contact-secret-5678", `{"errcode":60011,"errmsg":"no privilege"}`)

	code, out := runOn(t, f)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; output:\n%s", code, out)
	}
	for _, want := range []string{"48002", "60011", "通讯录编辑授权"} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "可以推送员工") {
		t.Errorf("a denied write must not pass:\n%s", out)
	}
}

func TestRunCanPinOneCredential(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)
	f.answersFor("app-secret-1234", `{"errcode":48002,"errmsg":"api forbidden"}`)

	code, out := runOn(t, f, "-credential", "app")
	if code != 1 {
		t.Fatalf("exit = %d, want 1; output:\n%s", code, out)
	}
	if len(f.secrets) != 1 || f.secrets[0] != "app-secret-1234" {
		t.Errorf("corpsecrets = %v, want only the application secret", f.secrets)
	}
}

// The read matrix says which directory endpoints a credential may call: the address-book sync assistant is refused
// on all of them from a new IP (48009), while a missing member (60111) means the call itself was allowed.
func TestProbeReadsListsEveryEndpointAndWhatItAnswers(t *testing.T) {
	f := newFake(t)
	f.route("/department/list", `{"errcode":48009,"errmsg":"api forbidden for contact assistant"}`)
	f.route("/user/simplelist", `{"errcode":48009,"errmsg":"api forbidden for contact assistant"}`)
	f.route("/user/list", `{"errcode":48009,"errmsg":"api forbidden for contact assistant"}`)
	f.route("/user/get", noMember)

	// exit 1: the read checks themselves failed (that is what the matrix is reporting)
	code, out := runOn(t, f, "-credential", "contact", "-read-only", "-probe-reads")
	if code != 1 {
		t.Fatalf("exit = %d, want 1; output:\n%s", code, out)
	}
	for _, path := range []string{"/department/list", "/user/simplelist?department_id=1", "/user/list?department_id=1", "/user/get?userid="} {
		if !strings.Contains(out, path) {
			t.Errorf("matrix misses %s:\n%s", path, out)
		}
	}
	if n := strings.Count(out, "✗ 48009"); n != 3 {
		t.Errorf("refusals = %d, want 3:\n%s", n, out)
	}
	if !strings.Contains(out, "✓ 60111 成员不存在") {
		t.Errorf("a missing member must count as an allowed read:\n%s", out)
	}
}

func TestRunExplainsAnUntrustedIP(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)
	f.route("/user/update", `{"errcode":60020,"errmsg":"not allow to access from your ip"}`)

	code, out := runOn(t, f, "-credential", "contact")
	if code != 1 || !strings.Contains(out, "可信 IP") {
		t.Fatalf("exit = %d, output:\n%s", code, out)
	}
}

func TestRunExplainsABadSecret(t *testing.T) {
	f := newFake(t)
	f.route("/gettoken", `{"errcode":40001,"errmsg":"invalid credential"}`)

	code, out := runOn(t, f)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; output:\n%s", code, out)
	}
	if !strings.Contains(out, "40001") || !strings.Contains(out, "WECOM_CORP_ID") {
		t.Errorf("output should name the code and the setting to fix:\n%s", out)
	}
}

func TestReadOnlySkipsTheWriteProbe(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)

	code, out := runOn(t, f, "-read-only")
	if code != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", code, out)
	}
	if f.hit("user/update") {
		t.Errorf("read-only must not probe writes: %v", f.called)
	}
	if !strings.Contains(out, "已跳过") || strings.Contains(out, "可以推送员工") {
		t.Errorf("a read-only run must not promise a push:\n%s", out)
	}
}

func TestUnprovenWriteIsNotAPass(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)
	f.route("/user/update", `{"errcode":0,"errmsg":"ok"}`)

	code, out := runOn(t, f, "-credential", "app")
	if code != 1 || !strings.Contains(out, "意外成功") {
		t.Fatalf("exit = %d, output:\n%s", code, out)
	}
	if f.hit("user/create") {
		t.Errorf("the probe must never call user/create")
	}
}

func TestProbeUpdateBodyIsANonExistentMember(t *testing.T) {
	f := newFake(t)
	readOnlyRoutes(f)
	f.route("/user/update", `{"errcode":60111,"errmsg":"user not found"}`)

	if code, out := runOn(t, f, "-credential", "app"); code != 0 {
		t.Fatalf("exit = %d, output:\n%s", code, out)
	}
	if len(f.bodies) == 0 {
		t.Fatalf("no request body recorded")
	}
	var body struct{ UserID, Name string }
	if err := json.Unmarshal([]byte(f.bodies[len(f.bodies)-1]), &body); err != nil {
		t.Fatalf("update body: %v", err)
	}
	if !strings.HasPrefix(body.UserID, "wecomcheck-") || body.Name == "" {
		t.Errorf("update body = %+v, want a probe id and a name", body)
	}
}

func TestEmptyVisibleRangeIsReported(t *testing.T) {
	f := newFake(t)
	f.route("/department/list", `{"errcode":0,"errmsg":"ok","department":[]}`)
	f.route("/user/update", `{"errcode":60111,"errmsg":"user not found"}`)

	code, out := runOn(t, f, "-credential", "app")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (no department to put a member in); output:\n%s", code, out)
	}
	if !strings.Contains(out, "可见范围") {
		t.Errorf("output should name the visible range:\n%s", out)
	}
}

func TestMissingCredentialsAskForThem(t *testing.T) {
	var out, errb bytes.Buffer
	code := run(config.WeComConfig{CorpID: "corp"}, nil, &out, &errb)
	if code != 2 || !strings.Contains(errb.String(), "WECOM_SECRET") {
		t.Fatalf("exit = %d, stderr = %q", code, errb.String())
	}
}

func TestMissingCorpIDAsksForIt(t *testing.T) {
	var out, errb bytes.Buffer
	code := run(config.WeComConfig{Secret: "app"}, nil, &out, &errb)
	if code != 2 || !strings.Contains(errb.String(), "WECOM_CORP_ID") {
		t.Fatalf("exit = %d, stderr = %q", code, errb.String())
	}
}

func TestUnknownCredentialIsRefused(t *testing.T) {
	code, out := runOn(t, newFake(t), "-credential", "robot")
	if code != 2 || !strings.Contains(out, "-credential") {
		t.Fatalf("exit = %d, output = %q", code, out)
	}
}

func TestContactCredentialWithoutTheSecretIsRefused(t *testing.T) {
	f := newFake(t)
	code, out := runWith(t, f, config.WeComConfig{CorpID: "corp", Secret: "app-secret"}, "-credential", "contact")
	if code != 2 || !strings.Contains(out, "WECOM_CONTACTS_SECRET") {
		t.Fatalf("exit = %d, output = %q", code, out)
	}
}
