//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func (f *allocFixture) resign(t *testing.T, date string) {
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(f.emp)+"/resign",
		map[string]any{"resign_date": date}), 200)
}

// A month a person worked keeps its allocation after they leave. The monthly view and the anomalies count them in the
// months up to the resign date and nowhere after it, so the settlement of those months does not lose the person.
func TestAllocationResignedPersonKeepsTheMonthsTheyWorked(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	f.resign(t, "2026-05-01")

	row, ok := f.present(t, "start_month=2026-01&end_month=2026-06")
	if !ok || row.Months != 4 || row.TotalPct != 100 || !row.IsValid || len(row.AbnormalMonths) != 0 {
		t.Fatalf("%+v ok=%v", row, ok)
	}
	if _, ok := f.present(t, "month=2026-05"); ok {
		t.Fatal("a resigned person must be absent from the month they stopped working")
	}
	res := f.anomalies(t, "start_month=2026-01&end_month=2026-06")
	if res.TotalEmployees != 1 || res.ValidCount != 1 || res.InvalidCount != 0 || len(res.Issues) != 0 {
		t.Fatalf("%+v", res)
	}
}

// The resign date is the first day not worked, like an assignment's leave date: the month they left in is still
// counted, up to that day.
func TestAllocationResignDateIsTheFirstDayNotCounted(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	f.resign(t, "2026-04-16")

	// four months counted, the last one at half: the period total is their average
	row, ok := f.present(t, "start_month=2026-01&end_month=2026-04")
	if !ok || row.Months != 4 || row.TotalPct != 88 || row.IsValid ||
		len(row.AbnormalMonths) != 1 || row.AbnormalMonths[0].Month != "2026-04" || row.AbnormalMonths[0].TotalPct != 50 {
		t.Fatalf("%+v ok=%v", row, ok)
	}
	if _, ok := f.present(t, "month=2026-05"); ok {
		t.Fatal("the month after the resign date must not count them")
	}
}

// Someone who left before the range was employed in none of its months.
func TestAllocationResignedBeforeRangeOmitted(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	f.resign(t, "2026-03-01")

	if _, ok := f.present(t, "start_month=2026-03&end_month=2026-06"); ok {
		t.Fatal("employee resigned before the range must be absent from monthly")
	}
	if res := f.anomalies(t, "start_month=2026-03&end_month=2026-06"); res.TotalEmployees != 0 || len(res.Issues) != 0 {
		t.Fatalf("%+v", res)
	}
}
