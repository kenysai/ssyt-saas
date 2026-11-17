//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The project team lists the people on it first and fetches the ones who left only when asked, so the list can leave a
// status out (exclude_status) as well as pick one (status).
func TestAssignmentsListCanLeaveOutAStatus(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	p := env.Project(t, client, "P", "P")
	stays, gone := env.Employee(t, "stays"), env.Employee(t, "gone")
	env.Assignment(t, stays, p, 100, "2024-01-01", "")
	left := env.Assignment(t, gone, p, 100, "2023-01-01", "2023-12-31")
	env.Exec(t, `UPDATE project_assignments SET status='left' WHERE id=$1`, left)

	count := func(query string) int {
		t.Helper()
		r := env.Do(t, testutil.Admin, "GET", "/api/allocations/assignments?project_id="+itoa(p)+query, nil)
		want(t, r, 200)
		var page struct {
			Total int `json:"total"`
			Items []struct {
				Status string `json:"status"`
			} `json:"items"`
		}
		r.Decode(t, &page)
		for _, it := range page.Items {
			if query == "&exclude_status=left" && it.Status == "left" {
				t.Fatalf("a left stint came back with exclude_status=left: %+v", page.Items)
			}
		}
		if page.Total != len(page.Items) {
			t.Fatalf("total %d does not match the %d rows returned", page.Total, len(page.Items))
		}
		return page.Total
	}

	if n := count(""); n != 2 {
		t.Fatalf("without a filter both stints are listed, got %d", n)
	}
	if n := count("&exclude_status=left"); n != 1 {
		t.Fatalf("exclude_status=left should leave only the running stint, got %d", n)
	}
	if n := count("&status=left"); n != 1 {
		t.Fatalf("status=left should list only the stint that ended, got %d", n)
	}
}
