package resumetext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// needTool skips when a real converter is not installed (a developer machine); scripts/test-tools.sh runs the
// tests in an image that has them and sets RESUMETEXT_REQUIRE_TOOLS so that a missing tool fails instead.
func needTool(t *testing.T, path, name string) {
	t.Helper()
	if path != "" {
		return
	}
	if os.Getenv("RESUMETEXT_REQUIRE_TOOLS") != "" {
		t.Fatalf("%s is not installed but RESUMETEXT_REQUIRE_TOOLS is set", name)
	}
	t.Skipf("%s not installed (run make test-tools)", name)
}

func golden(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "golden", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return b
}

// fakeTool writes an executable shell script that stands in for a converter.
func fakeTool(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustContain(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("text does not contain %q:\n%s", w, text)
		}
	}
}

// hasKangxi reports a Kangxi radical or CJK compatibility ideograph in text: what a PDF font's glyph mapping
// leaves behind and NormalizeText must turn into the ordinary character.
func hasKangxi(text string) bool {
	for _, r := range text {
		if (r >= 0x2e80 && r <= 0x2fdf) || (r >= 0xf900 && r <= 0xfaff) {
			return true
		}
	}
	return false
}

func globCount(t *testing.T, pattern string) int {
	t.Helper()
	m, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return len(m)
}
