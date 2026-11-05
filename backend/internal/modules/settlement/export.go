package settlement

import (
	"github.com/dgt-saas/backend/internal/modules/employee"
	"github.com/dgt-saas/backend/internal/modules/report"
)

const (
	xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	csvType  = "text/csv; charset=utf-8"
)

// The words of a file are Chinese, like the other exports (the screen translates; a file is one language).
var (
	kindLabels  = map[string]string{KindRegular: "普通", KindAdjustment: "调整"}
	levelLabels = map[employee.BaseLevel]string{
		employee.LevelIntern: "实习",
		employee.LevelJunior: "初级",
		employee.LevelMid:    "中级",
		employee.LevelSenior: "高级",
		employee.LevelStaff:  "资深",
		employee.LevelExpert: "专家",
	}
)

// ExportTable is the month as a table: one row per line, regular ones and the adjustments it carries. The anomalies
// are left out on purpose - they are a list of things to fix, and none of them has an amount.
func ExportTable(v *MonthView) report.Table {
	rows := make([][]any, 0, len(v.Lines))
	for _, l := range v.Lines {
		adjusts := any(nil)
		if l.AdjustsMonth != "" {
			adjusts = l.AdjustsMonth
		}
		rows = append(rows, []any{
			kindLabels[l.Kind],
			adjusts,
			l.EmployeeName,
			l.EmployeeNo,
			l.ProjectName,
			l.SupplyBU.Name,
			l.DemandBU.Name,
			levelLabel(l.BaseLevel),
			l.ManMonths,
			l.Rate,
			l.Amount,
		})
	}
	return report.Table{
		Sheet:   "内部结算",
		Columns: []string{"类型", "原月份", "员工", "工号", "项目", "借出方", "借入方", "职级", "人月", "单价（元/月）", "金额（元）"},
		Rows:    rows,
	}
}

// ExportFile builds the file: format is xlsx or csv, anything else is refused with the report module's error, so the
// two exports answer the same code.
func ExportFile(v *MonthView, format string) (data []byte, contentType, ext string, err error) {
	table := report.SafeTable(ExportTable(v))
	switch format {
	case "csv":
		data, err = report.BuildCSV(table)
		return data, csvType, "csv", err
	case "xlsx":
		data, err = report.BuildXLSX(table)
		return data, xlsxType, "xlsx", err
	}
	return nil, "", "", report.ErrUnsupportedFormat
}

// levelLabel names a level in the file; an employee without one gets the dash the screen shows.
func levelLabel(l string) string {
	if l == "" {
		return "-"
	}
	if name, ok := levelLabels[employee.BaseLevel(l)]; ok {
		return name
	}
	return l
}
