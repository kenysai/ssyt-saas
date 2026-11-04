//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// TestADepartmentKindFollowsItsPlaceInTheTree: a department says what it is for. Until the pages can set it, that is
// its place in the tree — the rule that used to be implied by every "top-level department" query.
func TestADepartmentKindFollowsItsPlaceInTheTree(t *testing.T) {
	env := testutil.New(t)

	root := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": "类型根部门"})
	want(t, root, 201)
	rootID := idOf(root.Map(t))
	if got := root.Map(t)["kind"]; got != "bu" {
		t.Errorf("a top-level department has kind %v, want bu", got)
	}

	child := rootID
	for depth, name := range []string{"类型一层", "类型二层"} {
		r := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": name, "parent_id": child})
		want(t, r, 201)
		if got := r.Map(t)["kind"]; got != "delivery" {
			t.Errorf("%s (depth %d) has kind %v, want delivery", name, depth+1, got)
		}
		child = idOf(r.Map(t))
	}

	// An explicit kind wins over the place in the tree: HR is neither a BU nor a delivery department.
	explicit := env.Do(t, testutil.Admin, "POST", "/api/departments",
		map[string]any{"name": "类型人事部", "kind": "function"})
	want(t, explicit, 201)
	if got := explicit.Map(t)["kind"]; got != "function" {
		t.Errorf("an explicitly function department has kind %v", got)
	}
	read := env.Do(t, testutil.Admin, "GET", "/api/departments/"+itoa(idOf(explicit.Map(t))), nil).Map(t)
	if got := read["kind"]; got != "function" {
		t.Errorf("the stored kind is %v, want function", got)
	}

	// A kind that is not one of the three is refused, by field.
	wantCoded(t, env.Do(t, testutil.Admin, "POST", "/api/departments",
		map[string]any{"name": "类型乱写", "kind": "profit-center"}), 400,
		"REQUEST_FIELD_INVALID", map[string]any{"field": "kind"})
}

// TestABUTakenUnderAParentStopsBeingABU: projects are attributed to a BU by id, so a BU that is dragged under another
// department is no longer one — the department it became delivers, and no new project can name it.
func TestABUTakenUnderAParentStopsBeingABU(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "类型客户")

	bu := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": "要被拖进去的BU"})
	want(t, bu, 201)
	buID := idOf(bu.Map(t))

	parent := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": "新的上级部门"})
	want(t, parent, 201)
	parentID := idOf(parent.Map(t))

	// A BU carrying a project refuses to stop being one, whichever write would do it.
	want(t, env.Do(t, testutil.Admin, "POST", "/api/projects",
		map[string]any{"client_id": client, "name": "占着这个BU的项目", "bu_id": buID}), 201)
	wantCoded(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(buID)+"/move",
		map[string]any{"parent_id": parentID}), 409, "DEPARTMENT_HAS_PROJECTS", map[string]any{"count": "1"})
	wantCoded(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(buID),
		map[string]any{"parent_id": parentID}), 409, "DEPARTMENT_HAS_PROJECTS", map[string]any{"count": "1"})

	// An empty BU moves: under a parent it delivers, back at the top level it is a BU again and projects can name it.
	free := env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": "没人占的BU"})
	want(t, free, 201)
	freeID := idOf(free.Map(t))

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(freeID)+"/move",
		map[string]any{"parent_id": parentID}), 200)
	if got := env.Do(t, testutil.Admin, "GET", "/api/departments/"+itoa(freeID), nil).Map(t)["kind"]; got != "delivery" {
		t.Errorf("a BU moved under a parent has kind %v, want delivery", got)
	}
	wantCoded(t, env.Do(t, testutil.Admin, "POST", "/api/projects",
		map[string]any{"client_id": client, "name": "拖进去之后建的项目", "bu_id": freeID}), 400,
		"PROJECT_BU_NOT_FOUND", nil)

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/departments/"+itoa(freeID)+"/move",
		map[string]any{"parent_id": nil}), 200)
	if got := env.Do(t, testutil.Admin, "GET", "/api/departments/"+itoa(freeID), nil).Map(t)["kind"]; got != "bu" {
		t.Errorf("a department moved back to the top level has kind %v, want bu", got)
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/projects",
		map[string]any{"client_id": client, "name": "回到顶层的项目", "bu_id": freeID}), 201)
}
