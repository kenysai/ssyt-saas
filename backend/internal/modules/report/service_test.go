package report

import "testing"

func dept(id int, parent *int, name string) deptRow {
	return deptRow{ID: id, ParentID: parent, Report: DepartmentSummaryReport{DepartmentID: id, DepartmentName: name}}
}

func TestOrderDepartmentsTreeOrderAndDepth(t *testing.T) {
	one, three := 1, 3
	missing := 99
	rows := []deptRow{
		dept(2, &one, "B-child"),   // child of 1
		dept(1, nil, "A-root"),     // root
		dept(3, nil, "C-root"),     // second root
		dept(4, &three, "D-child"), // child of 3
		dept(5, &missing, "E-orphan"),
		dept(6, &one, "F-child"),
	}
	got := orderDepartments(rows)
	wantIDs := []int{1, 2, 6, 3, 4, 5}
	wantDepth := []int{0, 1, 1, 0, 1, 0}
	if len(got) != len(wantIDs) {
		t.Fatalf("got %d rows", len(got))
	}
	for i := range got {
		if got[i].DepartmentID != wantIDs[i] || got[i].Depth != wantDepth[i] {
			t.Fatalf("row %d = id %d depth %d, want id %d depth %d", i, got[i].DepartmentID, got[i].Depth, wantIDs[i], wantDepth[i])
		}
	}
}

func TestNewPaged(t *testing.T) {
	all := []int{1, 2, 3, 4, 5}
	p := newPaged(all, 2, 2)
	if p.Total != 5 || p.TotalPages != 3 || len(p.Items) != 2 || p.Items[0] != 3 || p.Page != 2 || p.PageSize != 2 {
		t.Fatalf("unexpected page: %+v", p)
	}
	if p := newPaged(all, 9, 2); len(p.Items) != 0 || p.Items == nil {
		t.Fatalf("out-of-range page must be an empty non-nil slice: %+v", p)
	}
	if p := newPaged([]int{}, 1, 20); p.TotalPages != 0 || p.Items == nil {
		t.Fatalf("empty: %+v", p)
	}
}

func TestRound2(t *testing.T) {
	if round2(33.3333) != 33.33 || round2(2.005+0.0001) != 2.01 {
		t.Fatal("round2")
	}
}
