package wecom

import "testing"

func diffByID(v *DepartmentDiffView) map[int]DepartmentDiffItem {
	m := map[int]DepartmentDiffItem{}
	for _, it := range v.Items {
		m[it.DepartmentID] = it
	}
	return m
}

func ptr(i int) *int { return &i }

func TestComputeDepartmentDiff(t *testing.T) {
	// local: 1 Platform, 2 Wallet (under 1), 3 Ops (top level), 4 Data, 5 Same (name and place as WeCom), 6 A > 7 B
	locals := []diffLocal{
		{1, "Platform", 0}, {2, "Wallet", 1}, {3, "Ops", 0}, {4, "数据", 0}, {5, "Same", 1}, {6, "A", 0}, {7, "B", 6},
	}
	// WeCom: 1 公司 > 10 平台部 > (11 钱包组 > 12 运营 ; 15 Same) ; 13 数据 under the company ; 20 A under 21 B (B is A's child here)
	wx := []wxDepartment{
		{ID: 1, Name: "公司", ParentID: 0, Known: true},
		{ID: 10, Name: "平台部", ParentID: 1, Known: true},
		{ID: 11, Name: "钱包组", ParentID: 10, Known: true},
		{ID: 12, Name: "运营", ParentID: 11, Known: true},
		{ID: 13, Name: "数据", ParentID: 1, Known: true},
		{ID: 15, Name: " Same ", ParentID: 10, Known: true},
		{ID: 20, Name: "A", ParentID: 21, Known: true},
		{ID: 21, Name: "B", ParentID: 0, Known: true},
		{ID: 99, Name: "(企业微信部门 99)", ParentID: 0, Known: false}, // only an employee points at it
	}
	mapping := map[int]int{10: 1, 11: 2, 12: 3, 13: 4, 15: 5, 20: 6, 21: 7, 99: 4}
	got := diffByID(computeDepartmentDiff(wx, mapping, locals))

	// 1 Platform: renamed in WeCom; its WeCom parent (the company) is not mapped, so nothing to move it under
	if it := got[1]; !it.NameDiffers || it.WxName != "平台部" || it.ParentStatus != ParentUnknown {
		t.Fatalf("Platform: %+v", it)
	}
	// 2 Wallet: renamed; already under the department its WeCom parent stands for
	if it := got[2]; !it.NameDiffers || it.ParentStatus != ParentSame {
		t.Fatalf("Wallet: %+v", it)
	}
	// 3 Ops: renamed; WeCom has it under Wallet, here it is at the top level
	if it := got[3]; !it.NameDiffers || it.ParentStatus != ParentDiffers || it.WantedParentID == nil || *it.WantedParentID != 2 || it.LocalParentID != nil {
		t.Fatalf("Ops: %+v", it)
	}
	if got[3].WantedParentPath != "Platform / Wallet" {
		t.Fatalf("path of the wanted parent: %q", got[3].WantedParentPath)
	}
	// 4 数据: same name, and its parent is not mapped: no difference worth listing, and the placeholder 99 is ignored
	if _, listed := got[4]; listed {
		t.Fatalf("a department with nothing to take over must not be listed: %+v", got[4])
	}
	// 5 Same: the names are the same apart from spaces, and the place is the same
	if _, listed := got[5]; listed {
		t.Fatalf("spaces around a name are not a difference: %+v", got[5])
	}
	// 6 A: WeCom has A under B, but B is A's own sub-department here
	if it := got[6]; it.ParentStatus != ParentCycle {
		t.Fatalf("A: %+v", it)
	}
}

func TestComputeDepartmentDiffLeavesOutWhatIsAmbiguous(t *testing.T) {
	locals := []diffLocal{{1, "X", 0}}
	wx := []wxDepartment{{ID: 10, Name: "X1", Known: true}, {ID: 11, Name: "X2", Known: true}}
	v := computeDepartmentDiff(wx, map[int]int{10: 1, 11: 1}, locals)
	if len(v.Items) != 0 || v.Ambiguous != 2 || v.Compared != 0 {
		t.Fatalf("several WeCom departments for one local one: %+v", v)
	}
}

func TestComputeDepartmentDiffTopLevelInWeComIsTopLevelHere(t *testing.T) {
	locals := []diffLocal{{1, "A", 0}, {2, "B", 1}}
	wx := []wxDepartment{{ID: 10, Name: "A", ParentID: 0, Known: true}, {ID: 11, Name: "B", ParentID: 0, Known: true}}
	v := computeDepartmentDiff(wx, map[int]int{10: 1, 11: 2}, locals)
	// B is under A here but at the top in WeCom: it moves to the top level
	it := diffByID(v)[2]
	if it.ParentStatus != ParentDiffers || it.WantedParentID != nil {
		t.Fatalf("B: %+v", it)
	}
	if _, listed := diffByID(v)[1]; listed {
		t.Fatal("A is the same")
	}
}

func TestComputeDepartmentDiffIgnoresEmptyWeComNames(t *testing.T) {
	v := computeDepartmentDiff([]wxDepartment{{ID: 10, Name: "  ", Known: true}}, map[int]int{10: 1}, []diffLocal{{1, "A", 0}})
	if len(v.Items) != 0 || v.Compared != 0 {
		t.Fatalf("%+v", v)
	}
}
