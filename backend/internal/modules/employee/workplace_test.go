package employee

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

func intp(n int) *int { return &n }

func TestNormalizeBaseCity(t *testing.T) {
	cases := []struct {
		name, in string
		want     *string // nil = no base city
		err      error
	}{
		{"blank is none", "", nil, nil},
		{"only spaces is none", "  \t ", nil, nil},
		{"full-width space only is none", "\u3000", nil, nil},
		{"trimmed", "  上海 ", strp("上海"), nil},
		{"inner space kept", "New York", strp("New York"), nil},
		{"50 characters is fine (runes, not bytes)", strings.Repeat("城", 50), strp(strings.Repeat("城", 50)), nil},
		{"51 characters is too long", strings.Repeat("城", 51), nil, ErrBaseCityTooLong},
		{"padding does not count", " " + strings.Repeat("a", 50) + " ", strp(strings.Repeat("a", 50)), nil},
	}
	for _, c := range cases {
		got, err := normalizeBaseCity(c.in)
		if !errors.Is(err, c.err) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.err)
			continue
		}
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: normalizeBaseCity(%q) = %v, want %v", c.name, c.in, deref(got), deref(c.want))
		}
	}
}

func strp(s string) *string { return &s }

func deref(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func TestResolveWorkplace(t *testing.T) {
	cases := []struct {
		name               string
		current, requested *int
		want               *int
	}{
		{"omitted keeps the current one", intp(3), nil, intp(3)},
		{"omitted keeps none", nil, nil, nil},
		{"0 clears", intp(3), intp(0), nil},
		{"0 on none stays none", nil, intp(0), nil},
		{"an id replaces", intp(3), intp(5), intp(5)},
		{"an id sets", nil, intp(5), intp(5)},
	}
	for _, c := range cases {
		got := resolveWorkplace(c.current, c.requested)
		if !sameInt(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// the result never aliases the request, so changing the request later cannot change the employee
	req := intp(7)
	got := resolveWorkplace(nil, req)
	*req = 8
	if *got != 7 {
		t.Fatal("resolveWorkplace returned the request's pointer")
	}
}

func TestSameInt(t *testing.T) {
	if !sameInt(nil, nil) || !sameInt(intp(1), intp(1)) || sameInt(intp(1), nil) || sameInt(nil, intp(1)) || sameInt(intp(1), intp(2)) {
		t.Fatal("sameInt is wrong")
	}
}

func TestSelectCity(t *testing.T) {
	cases := []struct {
		name        string
		code, text  *string
		wantCode    *string
		wantText    *string
		wantChanged bool
		wantErr     error
	}{
		{"neither channel is mentioned: the Base地 stays as it is", nil, nil, nil, nil, false, nil},
		{"a code", strp("330100"), nil, strp("330100"), nil, true, nil},
		{"a code is trimmed", strp(" 330100 "), nil, strp("330100"), nil, true, nil},
		{"a text", nil, strp("  杭州 "), nil, strp("杭州"), true, nil},
		{"a text of spaces is none", nil, strp("  "), nil, nil, true, nil},
		{"an empty code clears both", strp(""), nil, nil, nil, true, nil},
		{"an empty code with a text stores the text", strp(""), strp("杭州"), nil, strp("杭州"), true, nil},
		{"both channels carrying a value is refused", strp("330100"), strp("杭州"), nil, nil, false, ErrEmployeeCityConflict},
		{"a blank text beside a code is not a second channel", strp("330100"), strp("   "), strp("330100"), nil, true, nil},
		{"a text that is too long is refused before anything else", nil, strp(strings.Repeat("城", 51)), nil, nil, false, ErrBaseCityTooLong},
	}
	for _, c := range cases {
		got, changed, err := selectCity(c.code, c.text)
		if !errors.Is(err, c.wantErr) || (err == nil) != (c.wantErr == nil) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
			continue
		}
		if changed != c.wantChanged || !sameString(got.code, c.wantCode) || !sameString(got.text, c.wantText) {
			t.Errorf("%s: got code=%v text=%v changed=%v, want code=%v text=%v changed=%v",
				c.name, deref(got.code), deref(got.text), changed, deref(c.wantCode), deref(c.wantText), c.wantChanged)
		}
	}
	// the result never aliases the request, so a caller changing it later cannot change the employee
	req := strp("330100")
	got, _, err := selectCity(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	*req = "330200"
	if *got.code != "330100" {
		t.Fatal("selectCity returned the request's pointer")
	}
}

func TestSameString(t *testing.T) {
	if !sameString(nil, nil) || !sameString(strp("a"), strp("a")) || sameString(strp("a"), nil) || sameString(nil, strp("a")) || sameString(strp("a"), strp("b")) {
		t.Fatal("sameString is wrong")
	}
}

func TestCheckWorkplace(t *testing.T) {
	active := &workplaceRef{ID: 1, Name: "A", IsActive: true}
	inactive := &workplaceRef{ID: 2, Name: "B", IsActive: false}
	cases := []struct {
		name        string
		ref         *workplaceRef
		newlyChosen bool
		want        error
	}{
		{"not found", nil, true, ErrWorkplaceNotFound},
		{"not found even when kept", nil, false, ErrWorkplaceNotFound},
		{"active, new", active, true, nil},
		{"active, kept", active, false, nil},
		{"inactive cannot be newly chosen", inactive, true, ErrWorkplaceInactive},
		{"inactive stays valid for whoever already has it", inactive, false, nil},
	}
	for _, c := range cases {
		if got := checkWorkplace(c.ref, c.newlyChosen); !errors.Is(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMergeBaseCitySuggestions(t *testing.T) {
	s := func(v string, n int, listed bool) BaseCitySuggestion {
		return BaseCitySuggestion{Value: v, Count: n, Listed: listed}
	}
	cases := []struct {
		name   string
		listed []string
		used   []BaseCitySuggestion
		want   []BaseCitySuggestion
	}{
		{"nothing", nil, nil, []BaseCitySuggestion{}},
		{
			"listed cities keep the list order and are offered with no employee",
			[]string{"北京", "上海"}, nil,
			[]BaseCitySuggestion{s("北京", 0, true), s("上海", 0, true)},
		},
		{
			"used texts of a listed city are counted together under the listed spelling",
			[]string{"北京", "Shanghai"},
			[]BaseCitySuggestion{s("北 京", 2, false), s("北京", 3, false), s("shanghai", 1, false), s("SHANG HAI", 4, false)},
			[]BaseCitySuggestion{s("北京", 5, true), s("Shanghai", 5, true)},
		},
		{
			"unlisted texts follow, most used first, then by text",
			[]string{"北京"},
			[]BaseCitySuggestion{s("杭州", 1, false), s("成都", 3, false), s("武汉", 1, false), s("北京", 1, false)},
			[]BaseCitySuggestion{s("北京", 1, true), s("成都", 3, false), s("杭州", 1, false), s("武汉", 1, false)},
		},
		{
			"an unlisted city written several ways is shown as its most used form, with the total",
			nil,
			[]BaseCitySuggestion{s("new york", 1, false), s("New York", 3, false), s("NEWYORK", 2, false)},
			[]BaseCitySuggestion{s("New York", 6, false)},
		},
		{
			"a tie between forms picks the smaller text, so the answer does not depend on the order of rows",
			nil,
			[]BaseCitySuggestion{s("b c", 2, false), s("B C", 2, false)},
			[]BaseCitySuggestion{s("B C", 4, false)},
		},
	}
	for _, c := range cases {
		got := mergeBaseCitySuggestions(c.listed, c.used)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, got, c.want)
		}
	}
	// the tie rule really is order independent
	a := mergeBaseCitySuggestions(nil, []BaseCitySuggestion{s("b c", 2, false), s("B C", 2, false)})
	b := mergeBaseCitySuggestions(nil, []BaseCitySuggestion{s("B C", 2, false), s("b c", 2, false)})
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("order dependent: %v vs %v", a, b)
	}
}

func TestImportWorkplacesFind(t *testing.T) {
	// keyed by text_key(name), which is unique across all live workplaces
	m := importWorkplaces{textkey.Key("上海总部"): 10, textkey.Key("Tech Park"): 11}
	cases := []struct {
		name     string
		text     string
		wantID   int
		wantCode string
		wantMsg  string
	}{
		{"by name", "上海总部", 10, "", ""},
		{"padding, inner spaces and case are ignored", "  techpark ", 11, "", ""},
		{"a full-width space is a space", "上海" + string(rune(0x3000)) + "总部", 10, "", ""},
		{"unknown name", "Tech Park 2", 0, "EMPLOYEE_IMPORT_WORKPLACE_NOT_FOUND", "找不到名为「Tech Park 2」的职场"},
		{"blank is unknown", "   ", 0, "EMPLOYEE_IMPORT_WORKPLACE_NOT_FOUND", "找不到名为「」的职场"},
	}
	for _, c := range cases {
		id, err := m.find(c.text)
		code, msg := "", ""
		if err != nil {
			code, msg, _ = apperrors.RowError(err)
		}
		if id != c.wantID || code != c.wantCode || msg != c.wantMsg {
			t.Errorf("%s: find = %d, %s %q; want %d, %s %q", c.name, id, code, msg, c.wantID, c.wantCode, c.wantMsg)
		}
	}
}

func TestImportRowError(t *testing.T) {
	internal := errors.New("something else")
	cases := []struct {
		err  error
		code string
		want string
	}{
		{ErrWorkplaceInactive, "EMPLOYEE_IMPORT_WORKPLACE_INACTIVE", "职场「老楼」已停用，不能再分配给员工"},
		{ErrWorkplaceNotFound, "EMPLOYEE_IMPORT_WORKPLACE_DELETED", "职场「老楼」不存在或已删除"},

		{ErrBaseCityTooLong, "EMPLOYEE_BASE_CITY_TOO_LONG", "Base地不能超过 50 个字符"},
		// an internal error is never shown to the user as it is
		{internal, "IMPORT_ROW_FAILED", "该行导入失败"},
	}
	for _, c := range cases {
		code, msg, details := apperrors.RowError(importRowError(c.err, "老楼"))
		if code != c.code || msg != c.want {
			t.Errorf("importRowError(%v) = %s %q, want %s %q", c.err, code, msg, c.code, c.want)
		}
		if c.code != "IMPORT_ROW_FAILED" && c.code != "EMPLOYEE_BASE_CITY_TOO_LONG" && details["workplace"] != "老楼" {
			t.Errorf("%s: details %v", c.code, details)
		}
	}
}
