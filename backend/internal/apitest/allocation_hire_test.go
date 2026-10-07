//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func (f *allocFixture) setHire(t *testing.T, date string) {
	if date == "" {
		f.env.Exec(t, `UPDATE employees SET hire_date = NULL WHERE id=$1`, f.emp)
		return
	}
	f.env.Exec(t, `UPDATE employees SET hire_date = $2 WHERE id=$1`, f.emp, date)
}

func (f *allocFixture) present(t *testing.T, query string) (periodRow, bool) {
	r := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?"+query, nil)
	want(t, r, 200)
	var rows []periodRow
	r.Decode(t, &rows)
	for _, row := range rows {
		if row.EmployeeID == f.emp {
			return row, true
		}
	}
	return periodRow{}, false
}

type anomalyRes struct {
	TotalEmployees int `json:"total_employees"`
	ValidCount     int `json:"valid_count"`
	InvalidCount   int `json:"invalid_count"`
	Issues         []struct {
		EmployeeID int `json:"employee_id"`
		Months     []struct {
			Month string `json:"month"`
		} `json:"months"`
	} `json:"issues"`
}

func (f *allocFixture) anomalies(t *testing.T, query string) anomalyRes {
	r := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/anomalies?"+query, nil)
	want(t, r, 200)
	var res anomalyRes
	r.Decode(t, &res)
	return res
}

func TestAllocationHireMidRangeCountsFromHireMonth(t *testing.T) {
	f := newAlloc(t)
	f.setHire(t, "2026-03-15")
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	row, ok := f.present(t, "start_month=2026-01&end_month=2026-04")
	if !ok || row.Months != 2 || !row.IsValid || len(row.AbnormalMonths) != 0 || row.TotalPct != 100 {
		t.Fatalf("%+v ok=%v", row, ok)
	}
	res := f.anomalies(t, "start_month=2026-01&end_month=2026-04")
	if res.TotalEmployees != 1 || res.ValidCount != 1 || res.InvalidCount != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestAllocationHiredAfterRangeOmitted(t *testing.T) {
	f := newAlloc(t)
	f.setHire(t, "2026-05-01")
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	if _, ok := f.present(t, "start_month=2026-01&end_month=2026-04"); ok {
		t.Fatal("employee hired after range must be absent from monthly")
	}
	res := f.anomalies(t, "start_month=2026-01&end_month=2026-04")
	if res.TotalEmployees != 0 || res.ValidCount != 0 || res.InvalidCount != 0 || len(res.Issues) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestAllocationNullHireDateCountsAllMonths(t *testing.T) {
	f := newAlloc(t)
	f.setHire(t, "")
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-03-01", "")
	row, ok := f.present(t, "start_month=2026-01&end_month=2026-04")
	if !ok || row.Months != 4 || row.IsValid || len(row.AbnormalMonths) != 2 ||
		row.AbnormalMonths[0].Month != "2026-01" || row.AbnormalMonths[1].Month != "2026-02" {
		t.Fatalf("%+v ok=%v", row, ok)
	}
	res := f.anomalies(t, "start_month=2026-01&end_month=2026-04")
	if res.TotalEmployees != 1 || res.InvalidCount != 1 || len(res.Issues) != 1 || len(res.Issues[0].Months) != 2 {
		t.Fatalf("%+v", res)
	}
}

func TestAllocationHireSingleMonth(t *testing.T) {
	f := newAlloc(t)
	f.setHire(t, "2026-03-15")
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	if _, ok := f.present(t, "month=2026-02"); ok {
		t.Fatal("employee must be absent before hire month")
	}
	row, ok := f.present(t, "month=2026-03")
	if !ok || row.Months != 1 || row.TotalPct != 100 || !row.IsValid {
		t.Fatalf("%+v ok=%v", row, ok)
	}
	if res := f.anomalies(t, "month=2026-02"); res.TotalEmployees != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestAllocationHireOverAllocatedOnlyCountedMonthsReported(t *testing.T) {
	f := newAlloc(t)
	f.setHire(t, "2026-03-15")
	f.env.Assignment(t, f.emp, f.p1, 100, "2026-01-01", "")
	f.env.Assignment(t, f.emp, f.p2, 100, "2026-04-01", "2026-04-30")
	row, ok := f.present(t, "start_month=2026-01&end_month=2026-04")
	if !ok || row.Months != 2 || row.IsValid || len(row.AbnormalMonths) != 1 || row.AbnormalMonths[0].Month != "2026-04" {
		t.Fatalf("%+v ok=%v", row, ok)
	}
	res := f.anomalies(t, "start_month=2026-01&end_month=2026-04")
	if len(res.Issues) != 1 || len(res.Issues[0].Months) != 1 || res.Issues[0].Months[0].Month != "2026-04" {
		t.Fatalf("%+v", res)
	}
}
