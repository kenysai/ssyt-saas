package report

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func countCharts(t *testing.T, data []byte) int {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/charts/chart") && strings.HasSuffix(f.Name, ".xml") {
			n++
		}
	}
	return n
}

func TestBuildCSV(t *testing.T) {
	tb := Table{Columns: []string{"名称", "备注", "数值"}, Rows: [][]any{
		{"张三", "a,b", 1.5},
		{"李\"四\"", "line1\nline2", 2},
	}}
	out, err := BuildCSV(tb)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing BOM")
	}
	s := string(out[3:])
	for _, want := range []string{"名称,备注,数值\n", "张三,\"a,b\",1.5\n", "\"李\"\"四\"\"\",\"line1\nline2\",2\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("csv missing %q in %q", want, s)
		}
	}
}

func TestBuildXLSX(t *testing.T) {
	cases := []struct {
		typ    string
		table  Table
		charts int
	}{
		{"employee_allocation", EmployeeAllocationTable([]EmployeeAllocationExportRow{{EmployeeID: 1, EmployeeName: "张三", TotalAllocation: 100, Month: "2026-07"}}), 1},
		{"project_summary", ProjectSummaryTable([]ProjectSummaryExportRow{{ProjectID: 1, ProjectName: "P", EmployeeCount: 3}}), 1},
		{"department_summary", DepartmentSummaryTable([]DepartmentSummaryExportRow{{DepartmentID: 1, DepartmentName: "D", EmployeeCount: 2}}), 1},
		{"monthly_trend", MonthlyTrendTable([]MonthlyTrendExportRow{{Month: "2026-07", Value: 3}}), 0},
		{"empty", EmployeeAllocationTable(nil), 0},
	}
	for _, c := range cases {
		t.Run(c.typ, func(t *testing.T) {
			data, err := BuildXLSX(c.table)
			if err != nil {
				t.Fatal(err)
			}
			if got := countCharts(t, data); got != c.charts {
				t.Errorf("charts = %d, want %d", got, c.charts)
			}
			f, err := excelize.OpenReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if f.GetSheetName(0) != "Report" {
				t.Errorf("sheet = %q", f.GetSheetName(0))
			}
			rows, _ := f.GetRows("Report")
			if len(rows) == 0 || rows[0][0] != c.table.Columns[0] {
				t.Errorf("header row wrong: %v", rows)
			}
		})
	}
}

func TestBuildXLSXCellTypes(t *testing.T) {
	data, err := BuildXLSX(Table{Columns: []string{"名", "数", "小数"}, Rows: [][]any{{"张三", 7, 2.5}}})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	defer f.Close()
	ct := func(cell string) excelize.CellType { v, _ := f.GetCellType("Report", cell); return v }
	isNum := func(c excelize.CellType) bool { return c == excelize.CellTypeNumber || c == excelize.CellTypeUnset }
	if isNum(ct("A2")) || !isNum(ct("B2")) || !isNum(ct("C2")) {
		t.Errorf("types: %v %v %v", ct("A2"), ct("B2"), ct("C2"))
	}
	if v, _ := f.GetCellValue("Report", "C2"); v != "2.5" {
		t.Errorf("C2 = %q", v)
	}
}

func TestPieChartCappedAtTenRows(t *testing.T) {
	rows := make([]ProjectSummaryExportRow, 15)
	data, err := BuildXLSX(ProjectSummaryTable(rows))
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/charts/chart") {
			rc, _ := f.Open()
			var b bytes.Buffer
			b.ReadFrom(rc)
			rc.Close()
			if !strings.Contains(b.String(), "$2:$K$11") && !strings.Contains(b.String(), "$K$2:$K$11") {
				t.Errorf("pie not capped to 10 rows: %s", b.String())
			}
		}
	}
}

func TestExportStoreSaveOpenCleanup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "exports")
	s := NewExportStore(dir)
	name, err := s.Save("employee_allocation", "csv", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "employee_allocation_") || !strings.HasSuffix(name, ".csv") {
		t.Errorf("name %q", name)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Errorf("dir perm %v", st.Mode().Perm())
	}
	name2, err := s.Save("employee_allocation", "csv", []byte("y"))
	if err != nil || name2 == name {
		t.Errorf("same-second collision not handled: %q %q %v", name, name2, err)
	}
	p, err := s.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "x" {
		t.Errorf("content %q", b)
	}
	if n, _ := s.Save("../evil/x", "c/sv", nil); strings.ContainsAny(n, "/\\") {
		t.Errorf("unsafe name %q", n)
	}

	// Cleanup only removes old files.
	old := filepath.Join(dir, name)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	n, err := s.Cleanup(24 * time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("cleanup removed %d, %v", n, err)
	}
	if _, err := s.Open(name); err == nil {
		t.Error("old file should be gone")
	}
	if _, err := s.Open(name2); err != nil {
		t.Error("fresh file should remain")
	}
}

func TestExportStoreOpenRejects(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "exports")
	s := NewExportStore(dir)
	if _, err := s.Save("a", "txt", []byte("ok")); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(base, "secret.txt")
	os.WriteFile(secret, []byte("s"), 0o600)
	if err := os.Symlink(secret, filepath.Join(dir, "link.txt")); err != nil {
		t.Skip("symlink unsupported")
	}
	os.Mkdir(filepath.Join(dir, "sub"), 0o700)

	for _, n := range []string{"", ".", "..", "../secret.txt", secret, "sub/x", `a\b`, "link.txt", "sub", "missing.txt", "x\x00"} {
		if _, err := s.Open(n); err == nil {
			t.Errorf("Open(%q) should fail", n)
		}
	}
}

func TestEmployeeAllocationTable(t *testing.T) {
	tb := EmployeeAllocationTable([]EmployeeAllocationExportRow{
		{EmployeeID: 1, EmployeeName: "A", EmployeeNo: "E1", DepartmentName: "D", TotalAllocation: 100, ProjectCount: 2, IsValid: true, Month: "2026-07", Months: 1},
		{EmployeeID: 2, EmployeeName: "B", Months: 2, PeriodStart: "2026-07", PeriodEnd: "2026-08", IsValid: false,
			AbnormalMonths: []ExportAbnormalMonth{{"2026-07", 200}, {"2026-08", 50}}},
	})
	wantCols := []string{"员工ID", "员工姓名", "员工编号", "部门", "总分配率", "项目数", "是否有效", "月份", "异常月份"}
	if strings.Join(tb.Columns, "|") != strings.Join(wantCols, "|") {
		t.Errorf("cols %v", tb.Columns)
	}
	if tb.Rows[0][6] != "是" || tb.Rows[0][7] != "2026-07" || tb.Rows[0][8] != "" {
		t.Errorf("row0 %v", tb.Rows[0])
	}
	if tb.Rows[1][6] != "否" || tb.Rows[1][7] != "2026-07 ~ 2026-08" || tb.Rows[1][8] != "2026-07(200%), 2026-08(50%)" {
		t.Errorf("row1 %v", tb.Rows[1])
	}
	if len(tb.Charts) != 1 || tb.Charts[0].Anchor != "J2" || tb.Charts[0].Type != "bar" {
		t.Errorf("charts %+v", tb.Charts)
	}
}

func TestProjectSummaryTable(t *testing.T) {
	amt := 1000.5
	zero := 0.0
	tb := ProjectSummaryTable([]ProjectSummaryExportRow{
		{ProjectID: 1, ProjectName: "P", ContractAmount: &amt, EmployeeCount: 3},
		{ProjectID: 2, ContractAmount: &zero},
		{ProjectID: 3},
	})
	if len(tb.Columns) != 12 || tb.Columns[9] != "合同金额" || tb.Columns[10] != "员工数" {
		t.Errorf("cols %v", tb.Columns)
	}
	if tb.Rows[0][9] != 1000.5 || tb.Rows[1][9] != "" || tb.Rows[2][9] != "" {
		t.Errorf("amounts %v %v %v", tb.Rows[0][9], tb.Rows[1][9], tb.Rows[2][9])
	}
	if tb.Charts[0].Type != "pie" || tb.Charts[0].MaxRows != 10 || tb.Charts[0].Anchor != "L2" {
		t.Errorf("chart %+v", tb.Charts)
	}
}

func TestDepartmentSummaryTable(t *testing.T) {
	tb := DepartmentSummaryTable([]DepartmentSummaryExportRow{{DepartmentID: 1, DepartmentName: "D", AvgAllocation: 33.3333}})
	if tb.Columns[5] != "平均分配率" || tb.Rows[0][5] != 33.33 {
		t.Errorf("%v %v", tb.Columns, tb.Rows[0])
	}
	if tb.Charts[0].Anchor != "G2" {
		t.Errorf("anchor")
	}
}

func TestMonthlyTrendTable(t *testing.T) {
	tb := MonthlyTrendTable([]MonthlyTrendExportRow{{"2026-07", 3, "x"}})
	if strings.Join(tb.Columns, "|") != "月份|数值|标签" || len(tb.Charts) != 0 {
		t.Errorf("%+v", tb)
	}
}

func TestNewReportTables(t *testing.T) {
	lvl := "senior"
	dept := "Eng"
	bo := BenchOverloadTable([]BenchOverloadReport{
		{EmployeeID: 1, EmployeeName: "Alice", EmployeeNo: "E1", BaseLevel: &lvl, DepartmentName: &dept, Category: "over", TotalAllocation: 200, ProjectCount: 2, Month: "2026-07", Months: 1},
	})
	if len(bo.Columns) != 10 || bo.Rows[0][5] != "超负荷(>100%)" {
		t.Errorf("BenchOverloadTable: %+v", bo)
	}

	cm := ClientManmonthTable([]ClientManmonthItem{
		{ProjectID: 1, ProjectName: "P1", BillingType: "TM", Status: "active", EmployeeCount: 2, TotalManMonths: 3.5, MonthlyManMonth: map[string]float64{"2026-06": 1.5, "2026-07": 2.0}},
	}, []string{"2026-06", "2026-07"})
	if len(cm.Columns) != 10 || cm.Columns[8] != "2026-06" || cm.Rows[0][9] != 2.0 {
		t.Errorf("ClientManmonthTable: %+v", cm)
	}

	hs := HeadcountStructureTable([]HeadcountStructureItem{
		{DepartmentID: 1, DepartmentName: "Eng", ActiveHeadcount: 10, NewHires: 2, Resignations: 1, NetChange: 1, TurnoverRate: 9.09, SeniorCount: 4},
	})
	if len(hs.Columns) != 13 || hs.Rows[0][6] != 9.09 || hs.Rows[0][10] != 4 {
		t.Errorf("HeadcountStructureTable: %+v", hs)
	}

	cc := CertificationCoverageTable([]CertificationCoverageItem{
		{ProjectID: 1, ProjectName: "P1", Status: "active", RequiredCertLevels: []string{"L1", "L2"}, ActiveMemberCount: 2, CertifiedCount: 1, UncertifiedCount: 1, CoverageRate: 50,
			UncertifiedMembers: []UncertifiedMember{{EmployeeID: 2, EmployeeName: "Bob", EmployeeNo: "E2"}}},
	})
	if len(cc.Columns) != 11 || cc.Rows[0][5] != "L1, L2" || cc.Rows[0][10] != "Bob(E2)" {
		t.Errorf("CertificationCoverageTable: %+v", cc)
	}

	pc := ProjectChurnTable([]ProjectChurnItem{
		{ProjectID: 1, ProjectName: "P1", Status: "active", CurrentMembers: 4, JoinedCount: 2, LeftCount: 1, TransferredIn: 1, TransferredOut: 0, RebalancedCount: 3, ChurnRate: 20},
	})
	if len(pc.Columns) != 12 || pc.Rows[0][11] != 20.0 {
		t.Errorf("ProjectChurnTable: %+v", pc)
	}
}
