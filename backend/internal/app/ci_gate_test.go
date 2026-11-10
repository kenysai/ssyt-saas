package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// No host Go, Node, npm or migrate are exposed to the launcher.
func TestCIGateUsesContainerToolsAndPreservesFailure(t *testing.T) {
	for _, code := range []string{"0", "37"} {
		t.Run(code, func(t *testing.T) {
			dir := t.TempDir()
			setupCIMock(t, dir, `#!/bin/sh
printf '%s\n' "$*" >> "$CI_COMMAND_LOG"
case "$*" in
 *'run --name dgt-ci-ci-regression-runner --no-deps runner') exit "$CI_TEST_EXIT";;
 *'down --volumes --remove-orphans') exit 19;;
esac
exit 0
`)
			if err := os.WriteFile(filepath.Join(dir, "openssl"), []byte("#!/bin/sh\nprintf 'disposable-test-password'\n"), 0700); err != nil {
				t.Fatal(err)
			}
			script, _ := filepath.Abs("../../../scripts/ci-test.sh")
			cmd := exec.Command("/bin/bash", script)
			cmd.Env = append(os.Environ(), "PATH="+dir, "CI_COMMAND_LOG="+filepath.Join(dir, "commands"), "CI_TEST_EXIT="+code, "BUILD_NUMBER=ci-regression")
			out, err := cmd.CombinedOutput()
			if (code == "0" && err != nil) || (code != "0" && (err == nil || cmd.ProcessState.ExitCode() != 37)) {
				t.Fatalf("exit propagation: %v: %s", err, out)
			}
			data, err := os.ReadFile(filepath.Join(dir, "commands"))
			if err != nil {
				t.Fatal(err)
			}
			calls := string(data)
			copyAt := strings.Index(calls, "cp dgt-ci-ci-regression-runner:/workspace/frontend/test-results/.")
			cleanupAt := strings.Index(calls, "down --volumes --remove-orphans")
			if copyAt < 0 || copyAt > cleanupAt {
				t.Fatalf("artifacts must be copied before cleanup: %s", calls)
			}
			for _, want := range []string{"--env-file /dev/null -p dgt-ci-ci-regression -f docker-compose.test.yml build runner", "up -d --wait postgres redis", "run --name dgt-ci-ci-regression-runner --no-deps runner", "down --volumes --remove-orphans"} {
				if !strings.Contains(calls, want) {
					t.Fatalf("missing %q in %s", want, calls)
				}
			}
		})
	}
}

func setupCIMock(t *testing.T, dir, docker string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0700); err != nil {
		t.Fatal(err)
	}
	mkdir, err := exec.LookPath("mkdir")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mkdir, filepath.Join(dir, "mkdir")); err != nil {
		t.Fatal(err)
	}
	dirname, err := exec.LookPath("dirname")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dirname, filepath.Join(dir, "dirname")); err != nil {
		t.Fatal(err)
	}
}

func TestConverterContainerFailureIsNotLost(t *testing.T) {
	dir := t.TempDir()
	setupCIMock(t, dir, `#!/bin/sh
printf '%s\n' "$*" >> "$CI_COMMAND_LOG"
case "$1" in
 create) printf 'test-container';;
 inspect) printf '42';;
esac
exit 0
`)
	script, _ := filepath.Abs("../../../scripts/test-tools.sh")
	cmd := exec.Command("/bin/bash", script)
	cmd.Env = append(os.Environ(), "PATH="+dir, "CI_COMMAND_LOG="+filepath.Join(dir, "commands"))
	out, err := cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 42 {
		t.Fatalf("container failure not propagated: %v: %s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "commands"))
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	if !strings.Contains(calls, "backend/. test-container:/src") || !strings.Contains(calls, "rm -f test-container") {
		t.Fatalf("copy/cleanup missing: %s", calls)
	}
	if strings.Contains(calls, "backend:/src") {
		t.Fatal("host workspace bind mount returned")
	}
}
