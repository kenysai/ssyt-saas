package project

import (
	"strings"
	"testing"
)

func TestNormalizeOptionalText(t *testing.T) {
	if v, ok := normalizeOptionalText("   ", 5); !ok || v != nil {
		t.Fatalf("blank should clear: %v %v", v, ok)
	}
	if v, ok := normalizeOptionalText(" 张三 ", 5); !ok || v == nil || *v != "张三" {
		t.Fatalf("should trim: %v %v", v, ok)
	}
	if _, ok := normalizeOptionalText(strings.Repeat("字", 6), 5); ok {
		t.Fatal("rune length over max must fail")
	}
	if _, ok := normalizeOptionalText(strings.Repeat("字", 5), 5); !ok {
		t.Fatal("rune length at max must pass")
	}
}
