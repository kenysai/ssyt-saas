package app

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// notMigrated are the modules whose handlers still answer errors in the old way (free-text messages under a generic
// code). Every other module must answer through response.Error / response.BindError with a defined code; remove a
// module from this list when it is migrated, and never add one.
var notMigrated = map[string]bool{
	"admin":             true,
	"allocation":        true,
	"assignmentlog":     true,
	"asset":             true,
	"auditlog":          true,
	"auth":              true,
	"basecity":          true,
	"company":           true,
	"employee":          true,
	"invoice":           true,
	"organization":      true,
	"position_config":   true,
	"project":           true,
	"recruit":           true,
	"report":            true,
	"tech_stack_config": true,
	"wecom":             true,
	"workplace":         true,
}

// forbidden are the ways of answering an error that bypass the codes: the free-text helpers, and sending the text of
// an internal error to the client (or comparing errors by their text).
var forbidden = []*regexp.Regexp{
	regexp.MustCompile(`response\.(BadRequest|Unauthorized|Forbidden|NotFound|Conflict|InternalError|Gone|PayloadTooLarge|ValidationError)\(`),
	regexp.MustCompile(`response\.\w+\(c,[^)]*err\.Error\(\)`),
	regexp.MustCompile(`\.Error = err\.Error\(\)`),
	regexp.MustCompile(`err\.Error\(\) ==`),
}

func TestModulesAnswerErrorsOnlyWithCodes(t *testing.T) {
	files, err := filepath.Glob("../modules/*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	more, err := filepath.Glob("../modules/*/*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, more...)
	if len(files) < 100 {
		t.Fatalf("found only %d files under ../modules: the scan is looking in the wrong place", len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		module := strings.Split(filepath.ToSlash(f), "/")[2]
		if notMigrated[module] {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			for _, re := range forbidden {
				if re.MatchString(line) {
					t.Errorf("%s:%d answers an error without a code (%s): %s", f, i+1, re, strings.TrimSpace(line))
				}
			}
		}
	}
}

var update = flag.Bool("update", false, "rewrite testdata/error_codes.txt from the defined errors")

// TestErrorCodesList keeps testdata/error_codes.txt equal to every error defined with apperrors.Def (this package
// imports every module, so all of them are registered): one line per code, "CODE<TAB>status<TAB>message". It is
// the list the frontend translates (errors.<CODE> in zh.json and en.json). After adding or changing a code, run
// go test ./internal/app -run TestErrorCodesList -update and review the diff.
func TestErrorCodesList(t *testing.T) {
	var b strings.Builder
	for _, e := range apperrors.Registered() {
		if strings.HasPrefix(e.Code, "TEST_") {
			continue
		}
		fmt.Fprintf(&b, "%s\t%d\t%s\n", e.Code, e.HTTPStatus(), e.Message)
	}
	got := b.String()
	path := filepath.Join("testdata", "error_codes.txt")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("%s is out of date; run go test ./internal/app -run TestErrorCodesList -update\n--- defined:\n%s", path, got)
	}
}
