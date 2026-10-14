package recruit

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sources returns the non-test Go files of this package and, when present, of the report package.
func sources(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range []string{".", "../report"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[f] = string(b)
		}
	}
	return out
}

// The pipeline condition is spelled in one place (PipelineOnly), so that no statistic can forget it or spell it
// differently.
func TestPipelineConditionIsSpelledOnlyInScopeGo(t *testing.T) {
	re := regexp.MustCompile(`candidate_scope\s*=\s*'pipeline'`)
	for f, src := range sources(t) {
		if filepath.Base(f) == "scope.go" && filepath.Dir(f) == "." {
			continue
		}
		if re.MatchString(src) {
			t.Errorf("%s spells the pipeline condition itself; use PipelineOnly", f)
		}
	}
}

// current_status is written by exactly one statement (WriteStatus), which only applyStatusChange calls, and
// the generic column updater is never handed the status.
func TestStatusHasASingleWritePoint(t *testing.T) {
	setRe := regexp.MustCompile(`(?i)SET\s+current_status\s*=`)
	writes := 0
	for f, src := range sources(t) {
		if filepath.Dir(f) != "." {
			continue
		}
		n := len(setRe.FindAllString(src, -1))
		if n > 0 && filepath.Base(f) != "candidate_repository.go" {
			t.Errorf("%s writes current_status; only Repository.WriteStatus may", f)
		}
		writes += n
		if strings.Contains(src, `colVal{"current_status"`) {
			t.Errorf("%s hands current_status to the generic updater", f)
		}
		if filepath.Base(f) != "candidate_service.go" && strings.Contains(src, ".WriteStatus(") {
			t.Errorf("%s calls WriteStatus; only applyStatusChange may", f)
		}
	}
	if writes != 2 { // the two branches of WriteStatus
		t.Errorf("want the 2 UPDATE branches of WriteStatus, found %d writes of current_status", writes)
	}
	svc, _ := os.ReadFile("candidate_service.go")
	if strings.Count(string(svc), ".WriteStatus(") != 1 {
		t.Error("candidate_service.go must call WriteStatus exactly once (in applyStatusChange)")
	}
}

// Only the recycle bin purge deletes candidate rows for real.
func TestCandidatesAreOnlyDeletedByPurge(t *testing.T) {
	re := regexp.MustCompile(`(?i)DELETE\s+FROM\s+candidates`)
	n := 0
	for f, src := range sources(t) {
		if filepath.Dir(f) == "." {
			n += len(re.FindAllString(src, -1))
			if re.MatchString(src) && filepath.Base(f) != "candidate_repository.go" {
				t.Errorf("%s deletes candidates", f)
			}
		}
	}
	if n != 1 {
		t.Errorf("want one DELETE FROM candidates (Purge), found %d", n)
	}
}
