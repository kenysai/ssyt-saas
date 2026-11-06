//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// employmentFixture covers the five ways a person's row can relate to today. The dates are relative to the
// server's business day, so the test does not go stale:
//
//	A  employed                    -> current
//	B  resigned a month ago        -> left
//	C  resigned next month         -> current (and the only upcoming)
//	D  resigned two years ago      -> left (the oldest)
//	E  active, hired next month    -> neither (not employed yet, not gone)
//
// A 'resigned' row without a date used to stand here. Migration 000231 forbids it (a resignation is one act: the
// status and the date are written together), so no database the tests run against can hold one any more; the
// former staff list is now always ordered by a date that is there.
type employmentFixture struct {
	env           *testutil.Env
	a, b, c, d, e int
}

func newEmploymentFixture(t *testing.T) *employmentFixture {
	t.Helper()
	env := testutil.New(t)
	f := &employmentFixture{env: env}
	f.a = env.Employee(t, "Emp-A")
	f.b = env.Employee(t, "Emp-B")
	f.c = env.Employee(t, "Emp-C")
	f.d = env.Employee(t, "Emp-D")
	f.e = env.Employee(t, "Emp-E")
	env.Exec(t, `UPDATE employees SET hire_date = business_today() - 400 WHERE id = $1`, f.a)
	env.Exec(t, `UPDATE employees SET hire_date = business_today() - 400, status = 'resigned', resign_date = business_today() - 30 WHERE id = $1`, f.b)
	env.Exec(t, `UPDATE employees SET hire_date = business_today() - 400, status = 'resigned', resign_date = business_today() + 30 WHERE id = $1`, f.c)
	env.Exec(t, `UPDATE employees SET hire_date = business_today() - 1100, status = 'resigned', resign_date = business_today() - 700 WHERE id = $1`, f.d)
	env.Exec(t, `UPDATE employees SET hire_date = business_today() + 30 WHERE id = $1`, f.e)
	return f
}

func (f *employmentFixture) list(t *testing.T, query string) ([]string, int) {
	t.Helper()
	r := f.env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=100"+query, nil)
	want(t, r, 200)
	var page struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	r.Decode(t, &page)
	names := []string{}
	for _, it := range page.Items {
		names = append(names, it["name"].(string))
	}
	return names, page.Total
}

func TestEmployeeListViewIsEmploymentNotStatus(t *testing.T) {
	f := newEmploymentFixture(t)

	// The list without a view keeps the old answer: every record, whatever its state.
	if got, total := f.list(t, ""); len(got) != 5 || total != 5 {
		t.Errorf("no view: %v (total %d), want all five", got, total)
	}

	// "Current" is on the payroll today, so a resignation dated in the future still counts and one dated in
	// the past does not.
	if got, total := f.list(t, "&employment=current"); !sameSet(got, []string{"Emp-A", "Emp-C"}) || total != 2 {
		t.Errorf("current: %v (total %d), want A and C", got, total)
	}
	if got, total := f.list(t, "&employment=upcoming"); !sameSet(got, []string{"Emp-C"}) || total != 1 {
		t.Errorf("upcoming: %v (total %d), want C", got, total)
	}
	// "Left" is dated in the past; it must not swallow the future hire.
	if got, total := f.list(t, "&employment=left"); !sameSet(got, []string{"Emp-B", "Emp-D"}) || total != 2 {
		t.Errorf("left: %v (total %d), want B and D", got, total)
	}
	if got, total := f.list(t, "&employment=all"); len(got) != 5 || total != 5 {
		t.Errorf("all: %v (total %d), want all five", got, total)
	}

	// employment and status are separate questions and combine with AND: the people employed today whose
	// stored status is already resigned are exactly the ones leaving soon.
	if got, _ := f.list(t, "&employment=current&status=resigned"); !sameSet(got, []string{"Emp-C"}) {
		t.Errorf("current+resigned: %v, want C", got)
	}

	// An unknown view is a 400 naming the parameter, like the other list filters.
	wantErr(t, f.env.Do(t, testutil.Admin, "GET", "/api/employees?employment=employed", nil), 400, "REQUEST_PARAM_INVALID")
}

func TestEmployeeListFormerStaffReadsNewestResignationFirst(t *testing.T) {
	f := newEmploymentFixture(t)
	got, _ := f.list(t, "&employment=left&sort=resign_date&order=desc")
	if len(got) != 2 || got[0] != "Emp-B" || got[1] != "Emp-D" {
		t.Fatalf("former staff order: %v, want [Emp-B Emp-D]", got)
	}
	asc, _ := f.list(t, "&employment=left&sort=resign_date&order=asc")
	if len(asc) != 2 || asc[0] != "Emp-D" || asc[1] != "Emp-B" {
		t.Fatalf("ascending reverses the two: %v, want [Emp-D Emp-B]", asc)
	}
}

func TestEmployeeOptionsOfferPeopleEmployedToday(t *testing.T) {
	f := newEmploymentFixture(t)
	options := func(query string) []string {
		t.Helper()
		r := f.env.Do(t, testutil.Admin, "GET", "/api/employees/options"+query, nil)
		want(t, r, 200)
		var out []map[string]any
		r.Decode(t, &out)
		return optionNames(out)
	}

	// A picker offers the people who are here today, which includes the one leaving next month: they can
	// still own a project, an interviewer slot or an asset until their last day. Emp-E is active but not
	// hired yet, so it is not here today either.
	if got := options(""); !sameSet(got, []string{"Emp-A", "Emp-C"}) {
		t.Errorf("options default: %v, want A and C", got)
	}

	// The stored status still wins when a caller asks for it, as the older pages do.
	if got := options("?status=active"); !sameSet(got, []string{"Emp-A", "Emp-E"}) {
		t.Errorf("options status=active: %v, want A and E", got)
	}
	if got := options("?status=all"); len(got) != 5 {
		t.Errorf("options status=all: %v, want all five", got)
	}
	// An explicit view beats status, so a new page can ask for both without guessing the precedence.
	if got := options("?employment=left&status=active"); !sameSet(got, []string{"Emp-B", "Emp-D"}) {
		t.Errorf("options employment=left&status=active: %v, want B and D", got)
	}
	want(t, f.env.Do(t, testutil.Admin, "GET", "/api/employees/options?employment=nope", nil), 400)
}
