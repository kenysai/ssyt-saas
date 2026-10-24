//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type treeNode struct {
	ID          int         `json:"id"`
	MemberCount *int        `json:"member_count"`
	Children    []*treeNode `json:"children"`
}

func memberCounts(nodes []*treeNode, out map[int]*int) map[int]*int {
	for _, n := range nodes {
		out[n.ID] = n.MemberCount
		memberCounts(n.Children, out)
	}
	return out
}

func TestDepartmentTreeCountsThePeopleOfEachDepartment(t *testing.T) {
	env := testutil.New(t)
	root, child, grandchild := env.DeptTree(t)
	env.Employee(t, "only-in-child", child)
	env.Employee(t, "in-both", child, root) // counted in each department they are in
	gone := env.Employee(t, "gone", child)
	env.Exec(t, `UPDATE employees SET deleted_at = now() WHERE id=$1`, gone) // a deleted employee is not counted

	r := env.Do(t, testutil.Admin, "GET", "/api/departments/tree", nil)
	want(t, r, 200)
	var body struct {
		Departments []*treeNode `json:"departments"`
	}
	r.Decode(t, &body)
	counts := memberCounts(body.Departments, map[int]*int{})

	for id, expected := range map[int]int{root: 1, child: 2, grandchild: 0} {
		got := counts[id]
		if got == nil {
			t.Fatalf("department %d: the tree must say how many people are in it", id)
		}
		if *got != expected {
			t.Errorf("department %d: member_count = %d, want %d", id, *got, expected)
		}
	}
}
