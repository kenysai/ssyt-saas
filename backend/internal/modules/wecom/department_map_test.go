package wecom

import (
	"reflect"
	"testing"
)

func TestNormalizeDeptName(t *testing.T) {
	same := [][2]string{
		{"BU-服务", "BU服务"},           // WeCom and the local tree spell it differently
		{"Team-Glocal", "team glocal"}, // case, hyphen, space
		{"其他（待设置部门）", "其他(待设置部门)"}, // full-width and half-width brackets
		{"Team1-VodaPay", "Team1_VodaPay"},
	}
	for _, p := range same {
		if normalizeDeptName(p[0]) != normalizeDeptName(p[1]) {
			t.Errorf("%q and %q should compare equal: %q vs %q", p[0], p[1], normalizeDeptName(p[0]), normalizeDeptName(p[1]))
		}
	}
	// but names that differ in what matters stay different
	for _, p := range [][2]string{{"BU2", "BU3"}, {"其他", "其他（待设置部门）"}, {"Team1-钱包团队", "钱包"}} {
		if normalizeDeptName(p[0]) == normalizeDeptName(p[1]) {
			t.Errorf("%q and %q must stay different", p[0], p[1])
		}
	}
	if normalizeDeptName(" - ") != "" {
		t.Error("punctuation alone is nothing")
	}
}

func TestPathOf(t *testing.T) {
	names := map[int]string{1: "公司", 2: "BU2", 3: "Team A"}
	parents := map[int]int{2: 1, 3: 2}
	if got := pathOf(3, names, parents); got != "公司 / BU2 / Team A" {
		t.Fatalf("path: %q", got)
	}
	if got := pathOf(1, names, parents); got != "公司" {
		t.Fatalf("root: %q", got)
	}
	loop := map[int]int{1: 2, 2: 1}
	if got := pathOf(1, map[int]string{1: "a", 2: "b"}, loop); got == "" {
		t.Fatal("a loop in the parents must end, not hang")
	}
}

func TestSuggestDepartment(t *testing.T) {
	ld := func(id int, name, parent string) localDept {
		return localDept{LocalDepartment: LocalDepartment{ID: id, Name: name, Path: parent + " / " + name}, ParentName: parent}
	}
	locals := []localDept{
		ld(1, "BU2", ""), ld(2, "Team-Wallet", "BU2"), ld(3, "Team-Wallet", "BU4"), ld(4, "BU服务", ""),
		ld(5, "测试组", "Team1-VodaPay"), ld(6, "Common", "BU1"), ld(7, "Common", "BU3"),
	}
	cases := []struct {
		name, parent string
		wantID       int
		wantReason   string
	}{
		{"BU2", "", 1, ReasonSameNameAndParent},
		{"Team-Wallet", "BU2", 2, ReasonSameNameAndParent},   // two of that name: the parent tells them apart
		{"Team-Wallet", "BU4", 3, ReasonSameNameAndParent},
		{"BU-服务", "数字盛世云图", 4, ReasonSameName},             // different spelling, the only one of that name; the parent differs
		{"测试组", "Team1-VodaPay", 5, ReasonSameNameAndParent},
		{"Team-Wallet", "BU9", 0, ""},                        // two of that name and neither parent matches: do not guess
		{"Common", "BU5", 0, ""},
		{"没有这个部门", "BU2", 0, ""},
		{"", "BU2", 0, ""},
	}
	for _, c := range cases {
		got := suggestDepartment(c.name, c.parent, locals)
		if c.wantID == 0 {
			if got != nil {
				t.Errorf("%q under %q: want no suggestion, got %+v", c.name, c.parent, got)
			}
			continue
		}
		if got == nil || got.Department.ID != c.wantID || got.Reason != c.wantReason {
			t.Errorf("%q under %q: want %d/%s, got %+v", c.name, c.parent, c.wantID, c.wantReason, got)
		}
	}
}

func TestPlanFill(t *testing.T) {
	mapping := map[int]int{10: 100, 11: 100, 12: 120, 13: 130} // 10 and 11 are one local department
	cands := []fillCandidate{
		{EmployeeID: 1, Name: "only main", WxDepts: []int{12}, MainWx: 12, LeaderWx: map[int]bool{}},
		{EmployeeID: 2, Name: "two that merge", WxDepts: []int{10, 11}, MainWx: 11, LeaderWx: map[int]bool{}},
		{EmployeeID: 3, Name: "main is the second", WxDepts: []int{12, 13}, MainWx: 13, LeaderWx: map[int]bool{}},
		{EmployeeID: 4, Name: "leader of one", WxDepts: []int{12, 13}, MainWx: 12, LeaderWx: map[int]bool{13: true}},
		{EmployeeID: 5, Name: "partly mapped", WxDepts: []int{99, 12}, MainWx: 99, LeaderWx: map[int]bool{}},
		{EmployeeID: 6, Name: "nothing mapped", WxDepts: []int{98, 99}, MainWx: 98, LeaderWx: map[int]bool{}},
		{EmployeeID: 7, Name: "nothing known", LeaderWx: map[int]bool{}},
	}
	got := planFill(cands, mapping)
	byID := map[int]FillOutcome{}
	for _, o := range got {
		byID[o.EmployeeID] = o
	}
	check := func(id int, status string, local []int, primary int) {
		t.Helper()
		o := byID[id]
		if o.Status != status || !reflect.DeepEqual(o.Local, local) || (status == FillFilled && o.PrimaryIdx != primary) {
			t.Errorf("employee %d: got %s %v primary %d, want %s %v primary %d", id, o.Status, o.Local, o.PrimaryIdx, status, local, primary)
		}
	}
	check(1, FillFilled, []int{120}, 0)
	check(2, FillFilled, []int{100}, 0)      // 10 and 11 count once
	check(3, FillFilled, []int{120, 130}, 1) // WeCom's main department is the primary one
	check(4, FillFilled, []int{120, 130}, 0)
	if !byID[4].Leader[130] || byID[4].Leader[120] {
		t.Errorf("leader flags: %v", byID[4].Leader)
	}
	check(5, FillFilled, []int{120}, 0) // the unmapped one adds nothing; the main is unmapped so the first is primary
	check(6, FillUnmapped, nil, 0)
	check(7, FillUnknown, nil, 0)
}
