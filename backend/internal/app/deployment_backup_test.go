package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBackupPublishesOnlyValidatedDump(t *testing.T) {
	script, err := filepath.Abs("../../../scripts/backup-production-db.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"valid", "empty", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			docker := `#!/bin/sh
case "$1" in
 inspect) exit 0;;
 exec)
  if [ "$2" = -i ]; then cat >/dev/null; [ "$BACKUP_TEST_MODE" != invalid ]; exit $?; fi
  [ "$BACKUP_TEST_MODE" = empty ] || printf 'test archive'
  exit 0;;
esac
exit 1
`
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", script)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "DEPLOY_BACKUP_DIR="+dir, "BUILD_NUMBER=42", "BACKUP_TEST_MODE="+mode)
			err := cmd.Run()
			_, published := os.Stat(filepath.Join(dir, "predeploy-42.dump"))
			if mode == "valid" {
				if err != nil || published != nil {
					t.Fatalf("valid backup failed: %v, %v", err, published)
				}
			} else if err == nil || published == nil {
				t.Fatalf("bad backup published: %v, %v", err, published)
			}
		})
	}
}
