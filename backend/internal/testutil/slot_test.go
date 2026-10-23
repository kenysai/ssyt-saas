package testutil

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// slotScript runs a copy of scripts/test-slot.sh in a temporary checkout whose root .env is dotEnv (none if empty),
// with only the given variables (plus PATH/HOME), so neither the developer's .env nor a TEST_* variable exported by
// make can leak into the case. It returns the checkout root, the printed KEY=VALUE pairs or the refusal text.
func slotScript(t *testing.T, dotEnv string, vars ...string) (string, map[string]string, string, bool) {
	t.Helper()
	src, err := os.ReadFile("../../../scripts/test-slot.sh")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "scripts", "test-slot.sh")
	if err := os.WriteFile(script, src, 0o755); err != nil {
		t.Fatal(err)
	}
	if dotEnv != "" {
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(dotEnv), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", script)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}, vars...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return root, nil, stderr.String(), false
	}
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		k, v, _ := strings.Cut(line, "=")
		got[k] = v
	}
	return root, got, "", true
}

const devDotEnv = "POSTGRES_DB=dgt_saas\nREDIS_URL=redis://localhost:6379/0\n"

// Each slot gets its own database, ports, Redis DB and output folders; slot 0 is the historical default.
func TestSlotScriptDerivesADistinctEnvironmentPerSlot(t *testing.T) {
	want := map[string][6]string{ // slot -> db, backend, web, redis, local dir under the root, output suffix
		"0": {"dgt_saas_test", "38110", "35273", "redis://localhost:6379/14", "/.local", ""},
		"1": {"dgt_saas_test_1", "38111", "35274", "redis://localhost:6379/13", "/.local/test-slot-1", "-slot-1"},
		"5": {"dgt_saas_test_5", "38115", "35278", "redis://localhost:6379/9", "/.local/test-slot-5", "-slot-5"},
	}
	for slot, w := range want {
		root, got, errText, ok := slotScript(t, devDotEnv, "TEST_ENV_SLOT="+slot)
		if !ok {
			t.Fatalf("slot %s refused: %s", slot, errText)
		}
		w[4] = root + w[4]
		keys := []string{"TEST_DB_NAME", "TEST_BACKEND_PORT", "TEST_WEB_PORT", "TEST_REDIS_URL", "TEST_LOCAL_DIR", "TEST_OUTPUT_SUFFIX"}
		for i, k := range keys {
			if got[k] != w[i] {
				t.Errorf("slot %s: %s = %q, want %q", slot, k, got[k], w[i])
			}
		}
	}
	if _, got, errText, ok := slotScript(t, ""); !ok || got["TEST_ENV_SLOT"] != "0" || got["TEST_DB_NAME"] != "dgt_saas_test" {
		t.Errorf("no TEST_ENV_SLOT and no .env: %v %s, want slot 0", got, errText)
	}
}

// Anything outside the slots, or an override that lands on the dev stack, is refused rather than silently shared.
// The checks hold without a root .env too (a fresh worktree has none).
func TestSlotScriptRefusesTheDevStack(t *testing.T) {
	for _, dotEnv := range []string{"", devDotEnv} {
		for _, vars := range [][]string{
			{"TEST_ENV_SLOT=6"}, {"TEST_ENV_SLOT=-1"}, {"TEST_ENV_SLOT=one"},
			{"TEST_BACKEND_PORT=38010"}, {"TEST_WEB_PORT=35173"}, {"TEST_ENV_SLOT=2", "TEST_WEB_PORT=38112"},
			{"TEST_DB_NAME=dgt_saas"}, {"POSTGRES_DB=dev_db", "TEST_DB_NAME=dev_db"},
			{"TEST_REDIS_URL=redis://localhost:6379/0"}, {"TEST_REDIS_URL=redis://localhost:6379"},
		} {
			if _, got, _, ok := slotScript(t, dotEnv, vars...); ok {
				t.Errorf("%v (.env %q) was accepted: %v", vars, dotEnv, got)
			}
		}
	}
	// the dev stack as the root .env describes it
	for _, vars := range [][]string{{"TEST_DB_NAME=my_dev"}, {"TEST_ENV_SLOT=1"}} {
		if _, got, _, ok := slotScript(t, "POSTGRES_DB=my_dev\nREDIS_URL=redis://localhost:6379/13\n", vars...); ok {
			t.Errorf("%v next to a dev stack on my_dev / Redis DB 13 was accepted: %v", vars, got)
		}
	}
	if _, got, errText, ok := slotScript(t, devDotEnv, "TEST_ENV_SLOT=3", "TEST_DB_NAME=my_test", "TEST_BACKEND_PORT=39000"); !ok ||
		got["TEST_DB_NAME"] != "my_test" || got["TEST_BACKEND_PORT"] != "39000" || got["TEST_WEB_PORT"] != "35276" {
		t.Errorf("explicit values outside the dev stack: %v %s, want them kept", got, errText)
	}
}

// The integration harness flushes its Redis DB: a slot other than 0 must say which one, or it would flush slot 0's.
func TestTestRedisURLFollowsTheSlot(t *testing.T) {
	t.Setenv("TEST_REDIS_URL", "")
	t.Setenv("TEST_ENV_SLOT", "")
	if u, err := testRedisURL(); err != nil || u != "redis://localhost:6379/14" {
		t.Errorf("slot 0: %q %v, want DB 14", u, err)
	}
	t.Setenv("TEST_ENV_SLOT", "2")
	if u, err := testRedisURL(); err == nil {
		t.Errorf("slot 2 without TEST_REDIS_URL: %q, want an error", u)
	}
	t.Setenv("TEST_REDIS_URL", "redis://localhost:6379/12")
	if u, err := testRedisURL(); err != nil || u != "redis://localhost:6379/12" {
		t.Errorf("slot 2 with TEST_REDIS_URL: %q %v", u, err)
	}
}

// The test backend writes files: each must go under its slot's folder ($LOCAL), never to a default shared with the
// dev backend and the other slots (REPORT_EXPORT_DIR defaulted to <tmp>/dgt-report-exports, where exports named
// by the second could overwrite each other). Any setting whose default lives in the temp dir must be set too.
func TestTestBackendKeepsItsFilesInItsSlot(t *testing.T) {
	script, err := os.ReadFile("../../../scripts/test-backend.sh")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile("../infra/config/config.go")
	if err != nil {
		t.Fatal(err)
	}
	dirs := []string{"STORAGE_BASE_DIR"}
	for _, m := range regexp.MustCompile(`getEnv\("([A-Z_]+)",[^\n]*os\.TempDir\(\)`).FindAllSubmatch(cfg, -1) {
		dirs = append(dirs, string(m[1]))
	}
	if len(dirs) < 2 {
		t.Fatal("found no setting that defaults to the temp dir in config.go; the scan is stale")
	}
	for _, name := range dirs {
		if !regexp.MustCompile(`\b` + name + `="\$LOCAL/`).Match(script) {
			t.Errorf("scripts/test-backend.sh does not set %s under $LOCAL", name)
		}
	}
}

// The test backend must never be able to reach the real TypeSafe service: its key is a made-up one and its base URL is
// the fake TypeSafe program the script starts, on the slot's own port.
func TestTestBackendTalksOnlyToTheFakeTypeSafe(t *testing.T) {
	b, err := os.ReadFile("../../../scripts/test-backend.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(b)
	for _, want := range []string{`TYPESAFE_API_KEY=fake-ts-key`, `TYPESAFE_BASE_URL="http://127.0.0.1:$TS_PORT/v1"`, `TS_PORT="$TEST_FAKE_TS_PORT"`} {
		if !strings.Contains(script, want) {
			t.Errorf("scripts/test-backend.sh lacks %s", want)
		}
	}
	if strings.Contains(script, "api.typesafe.ai") {
		t.Error("scripts/test-backend.sh names the real TypeSafe host")
	}
}

// The fake AI provider the test backend talks to has a port of its own per slot, and may not be the dev backend's,
// the dev frontend's or the slot's own backend or Vite port.
func TestSlotScriptGivesEachSlotItsOwnFakeAIPort(t *testing.T) {
	for slot, want := range map[string]string{"0": "38190", "1": "38191", "5": "38195"} {
		if _, got, errText, ok := slotScript(t, devDotEnv, "TEST_ENV_SLOT="+slot); !ok || got["TEST_FAKE_AI_PORT"] != want {
			t.Errorf("slot %s: TEST_FAKE_AI_PORT = %q (%s), want %s", slot, got["TEST_FAKE_AI_PORT"], errText, want)
		}
	}
	if _, got, _, ok := slotScript(t, devDotEnv, "TEST_FAKE_AI_PORT=39000"); !ok || got["TEST_FAKE_AI_PORT"] != "39000" {
		t.Errorf("an explicit port must win: %v", got)
	}
	for _, port := range []string{"38010", "35173", "38110", "35273"} {
		if _, _, errText, ok := slotScript(t, devDotEnv, "TEST_FAKE_AI_PORT="+port); ok {
			t.Errorf("TEST_FAKE_AI_PORT=%s was accepted", port)
		} else if !strings.Contains(errText, "port") {
			t.Errorf("TEST_FAKE_AI_PORT=%s: refusal does not say why: %q", port, errText)
		}
	}
}

// The fake TypeSafe service has a port of its own per slot (38170+N), clear of the dev stack and of the slot's other ports.
func TestSlotScriptGivesEachSlotItsOwnFakeTypeSafePort(t *testing.T) {
	for slot, want := range map[string]string{"0": "38170", "1": "38171", "5": "38175"} {
		if _, got, errText, ok := slotScript(t, devDotEnv, "TEST_ENV_SLOT="+slot); !ok || got["TEST_FAKE_TS_PORT"] != want {
			t.Errorf("slot %s: TEST_FAKE_TS_PORT = %q (%s), want %s", slot, got["TEST_FAKE_TS_PORT"], errText, want)
		}
	}
	// every port of one slot differs from every other of the same slot, and from the other slots' (no clash when
	// several slots run at once)
	seen := map[string]string{}
	for slot := 0; slot <= 5; slot++ {
		_, got, errText, ok := slotScript(t, devDotEnv, "TEST_ENV_SLOT="+strconv.Itoa(slot))
		if !ok {
			t.Fatalf("slot %d: %s", slot, errText)
		}
		for _, k := range []string{"TEST_BACKEND_PORT", "TEST_WEB_PORT", "TEST_FAKE_AI_PORT", "TEST_FAKE_TS_PORT"} {
			if prev, dup := seen[got[k]]; dup {
				t.Errorf("port %s is used twice: %s and slot %d %s", got[k], prev, slot, k)
			}
			seen[got[k]] = "slot " + strconv.Itoa(slot) + " " + k
		}
	}
	if _, got, _, ok := slotScript(t, devDotEnv, "TEST_FAKE_TS_PORT=39001"); !ok || got["TEST_FAKE_TS_PORT"] != "39001" {
		t.Errorf("an explicit port must win: %v", got)
	}
	for _, port := range []string{"38010", "35173", "38110", "35273", "38190"} {
		if _, _, errText, ok := slotScript(t, devDotEnv, "TEST_FAKE_TS_PORT="+port); ok {
			t.Errorf("TEST_FAKE_TS_PORT=%s was accepted", port)
		} else if !strings.Contains(errText, "port") {
			t.Errorf("TEST_FAKE_TS_PORT=%s: refusal does not say why: %q", port, errText)
		}
	}
}

// A TEST_DATABASE_URL in the environment is taken as given by make test-api and test-backend.sh, so it must name the
// database of the slot: the dev database, or another slot's, would be wiped by the tests.
func TestSlotScriptRefusesADatabaseURLOfAnotherDatabase(t *testing.T) {
	url := func(db string) string {
		return "TEST_DATABASE_URL=postgres://u:p@localhost:5433/" + db + "?sslmode=disable"
	}
	for _, vars := range [][]string{
		{url("dgt_saas")}, {"TEST_ENV_SLOT=1", url("dgt_saas_test")}, {"TEST_ENV_SLOT=1", url("dgt_saas")},
		{url("dgt_saas_test_1")}, {"TEST_ENV_SLOT=2", url("dgt_saas_test_1")}, {"TEST_ENV_SLOT=1", url("dgt_saas_test_10")},
	} {
		if _, got, _, ok := slotScript(t, devDotEnv, vars...); ok {
			t.Errorf("%v was accepted: %v", vars, got)
		}
	}
	for _, vars := range [][]string{
		{url("dgt_saas_test")}, {"TEST_ENV_SLOT=1", url("dgt_saas_test_1")}, {"TEST_ENV_SLOT=5", url("dgt_saas_test_5")},
		{"TEST_DB_NAME=my_test", url("my_test")},
	} {
		if _, _, errText, ok := slotScript(t, devDotEnv, vars...); !ok {
			t.Errorf("%v was refused: %s", vars, errText)
		}
	}
}

// scripts/test-backend.sh must not take a process that is already listening on its port for the test backend: it
// would wait for that process's /health and the tests would run against it. It stops before building anything.
func TestTestBackendRefusesABusyPort(t *testing.T) {
	for _, env := range [][]string{{"TEST_BACKEND_PORT"}, {"TEST_FAKE_AI_PORT"}, {"TEST_FAKE_TS_PORT"}} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		cmd := exec.Command("bash", "../../../scripts/test-backend.sh", "up")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "TEST_ENV_SLOT=5", env[0] + "=" + strconv.Itoa(port)}
		out, err := cmd.CombinedOutput()
		ln.Close()
		if err == nil || !strings.Contains(string(out), "already in use") {
			t.Errorf("%s busy: err %v, output %q; want a refusal saying the port is in use", env[0], err, out)
		}
	}
}
