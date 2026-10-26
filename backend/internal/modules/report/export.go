package report

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// DefaultSheetName is the worksheet name used by the Python exporter.
const DefaultSheetName = "Report"

// Table is a format-neutral tabular export (one sheet).
type Table struct {
	Sheet   string
	Columns []string
	Rows    [][]any
	Charts  []Chart
}

// Chart describes a native Excel chart. CategoryCol/ValueCol are 0-based
// column indexes; MaxRows (0 = all rows) caps the plotted data rows.
type Chart struct {
	Type        string // "bar" | "pie"
	Title       string
	XTitle      string
	YTitle      string
	CategoryCol int
	ValueCol    int
	Anchor      string
	Color       string // optional fill color, e.g. "#4F81BD"
	MaxRows     int
}

// ChartsFor returns the charts the Python exporter attached per report type.
// Categories use the name column (the Python code pointed at the ID column
// although its comments say names).
func ChartsFor(reportType string, rowCount int) []Chart {
	if rowCount <= 0 {
		return nil
	}
	switch reportType {
	case "employee_allocation":
		return []Chart{{Type: "bar", Title: "员工分配率分布", XTitle: "员工", YTitle: "分配率 (%)", CategoryCol: 1, ValueCol: 4, Anchor: "J2", Color: "#4F81BD"}}
	case "project_summary":
		return []Chart{{Type: "pie", Title: "项目员工分布", CategoryCol: 1, ValueCol: 10, Anchor: "L2", MaxRows: 10}}
	case "department_summary":
		return []Chart{{Type: "bar", Title: "部门员工分布", CategoryCol: 1, ValueCol: 2, Anchor: "G2", Color: "#9BBB59"}}
	}
	return nil
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r > 0x2E80 {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32)
	case bool:
		if x {
			return "是"
		}
		return "否"
	default:
		return fmt.Sprint(x)
	}
}

func quoteSheet(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

// BuildXLSX renders the table as an xlsx workbook with native charts.
func BuildXLSX(t Table) ([]byte, error) {
	sheet := t.Sheet
	if sheet == "" {
		sheet = DefaultSheetName
	}
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName(f.GetSheetName(0), sheet); err != nil {
		return nil, err
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#4F81BD"}, Pattern: 1},
		Border:    []excelize.Border{{Type: "left", Color: "000000", Style: 1}, {Type: "right", Color: "000000", Style: 1}, {Type: "top", Color: "000000", Style: 1}, {Type: "bottom", Color: "000000", Style: 1}},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}

	widths := make([]int, len(t.Columns))
	for i, c := range t.Columns {
		widths[i] = displayWidth(c)
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, c); err != nil {
			return nil, err
		}
	}
	if len(t.Columns) > 0 {
		last, _ := excelize.CoordinatesToCellName(len(t.Columns), 1)
		if err := f.SetCellStyle(sheet, "A1", last, headerStyle); err != nil {
			return nil, err
		}
	}
	for r, row := range t.Rows {
		for c, v := range row {
			if c >= len(t.Columns) {
				break
			}
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return nil, err
			}
			if w := displayWidth(cellText(v)); w > widths[c] {
				widths[c] = w
			}
		}
	}
	for i, w := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		w += 2
		if w > 60 {
			w = 60
		}
		if err := f.SetColWidth(sheet, col, col, float64(w)); err != nil {
			return nil, err
		}
	}

	for _, ch := range t.Charts {
		if err := addChart(f, sheet, t, ch); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func addChart(f *excelize.File, sheet string, t Table, ch Chart) error {
	n := len(t.Rows)
	if ch.MaxRows > 0 && n > ch.MaxRows {
		n = ch.MaxRows
	}
	if n == 0 {
		return nil
	}
	if ch.CategoryCol < 0 || ch.CategoryCol >= len(t.Columns) || ch.ValueCol < 0 || ch.ValueCol >= len(t.Columns) {
		return fmt.Errorf("chart %q: column index out of range", ch.Title)
	}
	colName := func(i int) string { s, _ := excelize.ColumnNumberToName(i + 1); return s }
	q := quoteSheet(sheet)
	cat := fmt.Sprintf("%s!$%s$2:$%s$%d", q, colName(ch.CategoryCol), colName(ch.CategoryCol), n+1)
	val := fmt.Sprintf("%s!$%s$2:$%s$%d", q, colName(ch.ValueCol), colName(ch.ValueCol), n+1)
	series := excelize.ChartSeries{
		Name:       fmt.Sprintf("%s!$%s$1", q, colName(ch.ValueCol)),
		Categories: cat,
		Values:     val,
	}
	if ch.Color != "" {
		series.Fill = excelize.Fill{Type: "pattern", Color: []string{ch.Color}, Pattern: 1}
	}
	c := &excelize.Chart{
		Series: []excelize.ChartSeries{series},
		Title:  []excelize.RichTextRun{{Text: ch.Title}},
	}
	switch ch.Type {
	case "bar":
		c.Type = excelize.Bar
		if ch.XTitle != "" {
			c.XAxis.Title = []excelize.RichTextRun{{Text: ch.XTitle}}
		}
		if ch.YTitle != "" {
			c.YAxis.Title = []excelize.RichTextRun{{Text: ch.YTitle}}
		}
	case "pie":
		c.Type = excelize.Pie
	default:
		return fmt.Errorf("unsupported chart type %q", ch.Type)
	}
	return f.AddChart(sheet, ch.Anchor, c)
}

// BuildCSV renders the table as UTF-8 CSV with a BOM (so Excel reads Chinese).
func BuildCSV(t Table) ([]byte, error) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	if err := w.Write(t.Columns); err != nil {
		return nil, err
	}
	for _, row := range t.Rows {
		rec := make([]string, len(row))
		for i, v := range row {
			rec[i] = cellText(v)
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------------------------------------------------------------- ExportStore

// ExportStore keeps generated export files in a single private directory.
type ExportStore struct {
	dir string
}

func NewExportStore(dir string) *ExportStore { return &ExportStore{dir: dir} }

var unsafeNameChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// Save writes data to <prefix>_<YYYYMMDD_HHMMSS>.<ext> and returns the file name.
func (s *ExportStore) Save(prefix, ext string, data []byte) (string, error) {
	prefix = unsafeNameChars.ReplaceAllString(prefix, "")
	ext = unsafeNameChars.ReplaceAllString(ext, "")
	if prefix == "" {
		prefix = "report"
	}
	if ext == "" {
		return "", errors.New("export: empty extension")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", err
	}
	stamp := time.Now().Format("20060102_150405")
	for i := 0; i < 1000; i++ {
		name := fmt.Sprintf("%s_%s.%s", prefix, stamp, ext)
		if i > 0 {
			name = fmt.Sprintf("%s_%s_%d.%s", prefix, stamp, i, ext)
		}
		fh, err := os.OpenFile(filepath.Join(s.dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		_, werr := fh.Write(data)
		cerr := fh.Close()
		if werr != nil {
			return "", werr
		}
		if cerr != nil {
			return "", cerr
		}
		return name, nil
	}
	return "", errors.New("export: cannot allocate file name")
}

// Open validates name and returns the absolute path of a regular file inside
// the store directory. Anything else yields ErrExportNotFound.
func (s *ExportStore) Open(name string) (string, error) {
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) ||
		strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) || !utf8.ValidString(name) {
		return "", ErrExportNotFound
	}
	realDir, err := filepath.EvalSymlinks(s.dir)
	if err != nil {
		return "", ErrExportNotFound
	}
	realDir, err = filepath.Abs(realDir)
	if err != nil {
		return "", ErrExportNotFound
	}
	real, err := filepath.EvalSymlinks(filepath.Join(realDir, name))
	if err != nil {
		return "", ErrExportNotFound
	}
	if filepath.Dir(real) != realDir {
		return "", ErrExportNotFound
	}
	st, err := os.Stat(real)
	if err != nil || !st.Mode().IsRegular() {
		return "", ErrExportNotFound
	}
	return real, nil
}

// Cleanup removes regular files older than maxAge and returns how many.
func (s *ExportStore) Cleanup(maxAge time.Duration) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cutoff := time.Now().Add(-maxAge)
	removed := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(s.dir, e.Name())); err == nil {
				removed++
			}
		}
	}
	return removed, nil
}

// ------------------------------------------------------------ report mappings

func cleanNum(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func yesNo(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

// ExportAbnormalMonth is one over/under-allocated month of an employee.
type ExportAbnormalMonth struct {
	Month           string
	TotalAllocation float64
}

type EmployeeAllocationExportRow struct {
	EmployeeID      any
	EmployeeName    string
	EmployeeNo      string
	DepartmentName  string
	TotalAllocation float64
	ProjectCount    int
	IsValid         bool
	Month           string
	Months          int
	PeriodStart     string
	PeriodEnd       string
	AbnormalMonths  []ExportAbnormalMonth
}

// AbnormalMonthsText renders "2026-07(200%), 2026-08(50%)".
func AbnormalMonthsText(ms []ExportAbnormalMonth) string {
	parts := make([]string, len(ms))
	for i, m := range ms {
		parts[i] = fmt.Sprintf("%s(%s%%)", m.Month, cleanNum(m.TotalAllocation))
	}
	return strings.Join(parts, ", ")
}

func EmployeeAllocationTable(rows []EmployeeAllocationExportRow) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"员工ID", "员工姓名", "员工编号", "部门", "总分配率", "项目数", "是否有效", "月份", "异常月份"},
	}
	for _, r := range rows {
		month := r.Month
		if r.Months > 1 {
			month = r.PeriodStart + " ~ " + r.PeriodEnd
		}
		t.Rows = append(t.Rows, []any{r.EmployeeID, r.EmployeeName, r.EmployeeNo, r.DepartmentName,
			r.TotalAllocation, r.ProjectCount, yesNo(r.IsValid), month, AbnormalMonthsText(r.AbnormalMonths)})
	}
	t.Charts = ChartsFor("employee_allocation", len(t.Rows))
	return t
}

type ProjectSummaryExportRow struct {
	ProjectID       any
	ProjectName     string
	ProjectCode     string
	ClientName      string
	Status          string
	Phase           string
	OwnerName       string
	StartDate       string
	EndDate         string
	ContractAmount  *float64 // nil or 0 is written as empty (Python `or ""`)
	EmployeeCount   int
	TotalAllocation float64
}

func ProjectSummaryTable(rows []ProjectSummaryExportRow) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"项目ID", "项目名称", "项目代码", "客户", "状态", "阶段", "负责人", "开始日期", "结束日期", "合同金额", "员工数", "总分配率"},
	}
	for _, r := range rows {
		var amount any = ""
		if r.ContractAmount != nil && *r.ContractAmount != 0 {
			amount = *r.ContractAmount
		}
		t.Rows = append(t.Rows, []any{r.ProjectID, r.ProjectName, r.ProjectCode, r.ClientName, r.Status, r.Phase,
			r.OwnerName, r.StartDate, r.EndDate, amount, r.EmployeeCount, r.TotalAllocation})
	}
	t.Charts = ChartsFor("project_summary", len(t.Rows))
	return t
}

type DepartmentSummaryExportRow struct {
	DepartmentID       any
	DepartmentName     string
	EmployeeCount      int
	ActiveProjectCount int
	TotalAllocation    float64
	AvgAllocation      float64
}

func DepartmentSummaryTable(rows []DepartmentSummaryExportRow) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"部门ID", "部门名称", "员工数", "活跃项目数", "总分配率", "平均分配率"},
	}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{r.DepartmentID, r.DepartmentName, r.EmployeeCount, r.ActiveProjectCount,
			r.TotalAllocation, math.Round(r.AvgAllocation*100) / 100})
	}
	t.Charts = ChartsFor("department_summary", len(t.Rows))
	return t
}

type MonthlyTrendExportRow struct {
	Month string
	Value float64
	Label string
}

func MonthlyTrendTable(rows []MonthlyTrendExportRow) Table {
	t := Table{Sheet: DefaultSheetName, Columns: []string{"月份", "数值", "标签"}}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{r.Month, r.Value, r.Label})
	}
	return t
}

func categoryText(cat string) string {
	switch cat {
	case "idle":
		return "闲置(0%)"
	case "under":
		return "负荷不足(<100%)"
	case "over":
		return "超负荷(>100%)"
	default:
		return cat
	}
}

func BenchOverloadTable(rows []BenchOverloadReport) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"员工ID", "员工姓名", "员工编号", "公司等级", "部门", "状态类型", "总分配率", "项目数", "周期", "异常月份"},
	}
	for _, r := range rows {
		period := r.Month
		if r.Months > 1 {
			period = r.PeriodStart + " ~ " + r.PeriodEnd
		}
		ab := make([]ExportAbnormalMonth, len(r.AbnormalMonths))
		for i, a := range r.AbnormalMonths {
			ab[i] = ExportAbnormalMonth{Month: a.Month, TotalAllocation: float64(a.TotalAllocation)}
		}
		t.Rows = append(t.Rows, []any{
			r.EmployeeID, r.EmployeeName, r.EmployeeNo, deref(r.BaseLevel), deref(r.DepartmentName),
			categoryText(r.Category), r.TotalAllocation, r.ProjectCount, period, AbnormalMonthsText(ab),
		})
	}
	return t
}

func ClientManmonthTable(rows []ClientManmonthItem, months []string) Table {
	cols := []string{"项目ID", "项目名称", "项目代码", "客户", "计费模式", "状态", "参与人数", "累计人月"}
	cols = append(cols, months...)
	t := Table{Sheet: DefaultSheetName, Columns: cols}
	for _, r := range rows {
		row := []any{
			r.ProjectID, r.ProjectName, deref(r.ProjectCode), deref(r.ClientName),
			r.BillingType, r.Status, r.EmployeeCount, r.TotalManMonths,
		}
		for _, m := range months {
			row = append(row, r.MonthlyManMonth[m])
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func HeadcountStructureTable(rows []HeadcountStructureItem) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"部门ID", "部门名称", "在职人数", "本期入职", "本期离职", "净增减", "离职率(%)", "实习", "初级", "中级", "高级", "资深", "专家"},
	}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.DepartmentID, r.DepartmentName, r.ActiveHeadcount, r.NewHires, r.Resignations,
			r.NetChange, r.TurnoverRate,
			r.InternCount, r.JuniorCount, r.MidCount, r.SeniorCount, r.StaffCount, r.ExpertCount,
		})
	}
	return t
}

func CertificationCoverageTable(rows []CertificationCoverageItem) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"项目ID", "项目名称", "项目代码", "客户", "状态", "要求认证等级", "在项人数", "已持证人数", "未持证人数", "持证覆盖率(%)", "未持证人员"},
	}
	for _, r := range rows {
		names := make([]string, len(r.UncertifiedMembers))
		for i, m := range r.UncertifiedMembers {
			names[i] = fmt.Sprintf("%s(%s)", m.EmployeeName, m.EmployeeNo)
		}
		t.Rows = append(t.Rows, []any{
			r.ProjectID, r.ProjectName, deref(r.ProjectCode), deref(r.ClientName), r.Status,
			strings.Join(r.RequiredCertLevels, ", "),
			r.ActiveMemberCount, r.CertifiedCount, r.UncertifiedCount, r.CoverageRate,
			strings.Join(names, ", "),
		})
	}
	return t
}

func ProjectChurnTable(rows []ProjectChurnItem) Table {
	t := Table{
		Sheet:   DefaultSheetName,
		Columns: []string{"项目ID", "项目名称", "项目代码", "客户", "状态", "当前在项人数", "本期入项", "本期出项", "调入", "调出", "占比调整次数", "变动率(%)"},
	}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.ProjectID, r.ProjectName, deref(r.ProjectCode), deref(r.ClientName), r.Status,
			r.CurrentMembers, r.JoinedCount, r.LeftCount, r.TransferredIn, r.TransferredOut, r.RebalancedCount, r.ChurnRate,
		})
	}
	return t
}
