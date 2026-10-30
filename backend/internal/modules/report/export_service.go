package report

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/allocation"
)

// ExportMaxAge is how long generated export files are kept.
const ExportMaxAge = 24 * time.Hour

// exportPageSize is the internal page size used to pull full data sets.
const exportPageSize = 1000

// ErrExportNotConfigured: the server was started without an export directory (an internal error).
var ErrExportNotConfigured = errors.New("export store not configured")

// ExportRequest mirrors the Python ExportRequest.
type ExportRequest struct {
	ReportType    string         `json:"report_type"`
	Format        string         `json:"format"`
	Filters       map[string]any `json:"filters"`
	IncludeCharts bool           `json:"include_charts"`
}

// ExportResult mirrors the Python ExportResponse. FilePath is a path relative to /api.
type ExportResult struct {
	FilePath  string    `json:"file_path"`
	FileName  string    `json:"file_name"`
	FileSize  int       `json:"file_size"`
	CreatedAt time.Time `json:"created_at"`
}

// SetExportStore enables Export.
func (s *Service) SetExportStore(store *ExportStore) { s.exports = store }

func filterString(f map[string]any, key string) string {
	switch v := f[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func filterInt(f map[string]any, key string) int {
	switch v := f[key].(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

func fetchAll[T any](fetch func(page int) (*Paged[T], error)) ([]T, error) {
	var out []T
	for page := 1; ; page++ {
		p, err := fetch(page)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if page >= p.TotalPages {
			return out, nil
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Service) exportTable(ctx context.Context, req *ExportRequest) (Table, error) {
	f := req.Filters
	switch req.ReportType {
	case "employee_allocation":
		rows, err := fetchAll(func(page int) (*Paged[EmployeeAllocationReport], error) {
			return s.GetEmployeeAllocation(ctx, &EmployeeAllocationFilter{
				Month: filterString(f, "month"), StartMonth: filterString(f, "start_month"), EndMonth: filterString(f, "end_month"),
				DepartmentID: filterInt(f, "department_id"), EmployeeID: filterInt(f, "employee_id"), Page: page, PageSize: exportPageSize,
			})
		})
		if err != nil {
			return Table{}, err
		}
		out := make([]EmployeeAllocationExportRow, len(rows))
		for i, r := range rows {
			ab := make([]ExportAbnormalMonth, len(r.AbnormalMonths))
			for j, a := range r.AbnormalMonths {
				ab[j] = ExportAbnormalMonth{Month: a.Month, TotalAllocation: float64(a.TotalAllocation)}
			}
			out[i] = EmployeeAllocationExportRow{EmployeeID: r.EmployeeID, EmployeeName: r.EmployeeName, EmployeeNo: r.EmployeeNo,
				DepartmentName: deref(r.DepartmentName), TotalAllocation: float64(r.TotalAllocation), ProjectCount: r.ProjectCount,
				IsValid: r.IsValid, Month: r.Month, Months: r.Months, PeriodStart: r.PeriodStart, PeriodEnd: r.PeriodEnd, AbnormalMonths: ab}
		}
		return EmployeeAllocationTable(out), nil
	case "project_summary":
		rows, err := fetchAll(func(page int) (*Paged[ProjectSummaryReport], error) {
			return s.GetProjectSummary(ctx, &ProjectSummaryFilter{Status: filterString(f, "status"),
				ClientID: filterInt(f, "client_id"), OwnerID: filterInt(f, "owner_id"), Page: page, PageSize: exportPageSize})
		})
		if err != nil {
			return Table{}, err
		}
		out := make([]ProjectSummaryExportRow, len(rows))
		for i, r := range rows {
			out[i] = ProjectSummaryExportRow{ProjectID: r.ProjectID, ProjectName: r.ProjectName, ProjectCode: deref(r.ProjectCode),
				ClientName: deref(r.ClientName), Status: r.Status, Phase: deref(r.Phase), OwnerName: deref(r.OwnerName),
				StartDate: deref(r.StartDate), EndDate: deref(r.EndDate), ContractAmount: r.ContractAmount,
				EmployeeCount: r.EmployeeCount, TotalAllocation: float64(r.TotalAllocation)}
		}
		return ProjectSummaryTable(out), nil
	case "department_summary":
		rows, err := fetchAll(func(page int) (*Paged[DepartmentSummaryReport], error) {
			return s.GetDepartmentSummary(ctx, page, exportPageSize)
		})
		if err != nil {
			return Table{}, err
		}
		out := make([]DepartmentSummaryExportRow, len(rows))
		for i, r := range rows {
			out[i] = DepartmentSummaryExportRow{DepartmentID: r.DepartmentID, DepartmentName: r.DepartmentName, EmployeeCount: r.EmployeeCount,
				ActiveProjectCount: r.ActiveProjectCount, TotalAllocation: float64(r.TotalAllocation), AvgAllocation: r.AvgAllocation}
		}
		return DepartmentSummaryTable(out), nil
	case "monthly_trend":
		metric := filterString(f, "metric")
		if metric == "" {
			metric = MetricActiveEmployees
		}
		res, err := s.GetMonthlyTrend(ctx, metric, filterString(f, "start_month"), filterString(f, "end_month"))
		if err != nil {
			return Table{}, err
		}
		out := make([]MonthlyTrendExportRow, len(res.Data))
		for i, p := range res.Data {
			out[i] = MonthlyTrendExportRow{Month: p.Month, Value: p.Value}
		}
		return MonthlyTrendTable(out), nil
	case "bench_overload":
		rows, err := fetchAll(func(page int) (*Paged[BenchOverloadReport], error) {
			return s.GetBenchOverload(ctx, &BenchOverloadFilter{
				Month: filterString(f, "month"), StartMonth: filterString(f, "start_month"), EndMonth: filterString(f, "end_month"),
				DepartmentID: filterInt(f, "department_id"), Category: filterString(f, "category"),
				Page: page, PageSize: exportPageSize,
			})
		})
		if err != nil {
			return Table{}, err
		}
		return BenchOverloadTable(rows), nil
	case "client_manmonth":
		month := filterString(f, "month")
		startMonth := filterString(f, "start_month")
		endMonth := filterString(f, "end_month")
		parsedMonths, err := allocation.ParseMonthRange(month, startMonth, endMonth)
		if err != nil {
			return Table{}, err
		}
		monthStrs := make([]string, len(parsedMonths))
		for i, m := range parsedMonths {
			monthStrs[i] = m.Format("2006-01")
		}
		rows, err := fetchAll(func(page int) (*Paged[ClientManmonthItem], error) {
			return s.GetClientManmonth(ctx, &ClientManmonthFilter{
				Month: month, StartMonth: startMonth, EndMonth: endMonth,
				ClientID: filterInt(f, "client_id"), ProjectID: filterInt(f, "project_id"),
				Page: page, PageSize: exportPageSize,
			})
		})
		if err != nil {
			return Table{}, err
		}
		return ClientManmonthTable(rows, monthStrs), nil
	case "headcount_structure":
		rows, err := fetchAll(func(page int) (*Paged[HeadcountStructureItem], error) {
			return s.GetHeadcountStructure(ctx, &HeadcountStructureFilter{
				Month: filterString(f, "month"), StartMonth: filterString(f, "start_month"), EndMonth: filterString(f, "end_month"),
				DepartmentID: filterInt(f, "department_id"), Page: page, PageSize: exportPageSize,
			})
		})
		if err != nil {
			return Table{}, err
		}
		return HeadcountStructureTable(rows), nil
	case "certification_coverage":
		rows, err := fetchAll(func(page int) (*Paged[CertificationCoverageItem], error) {
			return s.GetCertificationCoverage(ctx, &CertificationCoverageFilter{
				ClientID: filterInt(f, "client_id"), Status: filterString(f, "status"),
				Page: page, PageSize: exportPageSize,
			})
		})
		if err != nil {
			return Table{}, err
		}
		return CertificationCoverageTable(rows), nil
	case "project_churn":
		rows, err := fetchAll(func(page int) (*Paged[ProjectChurnItem], error) {
			return s.GetProjectChurn(ctx, &ProjectChurnFilter{
				Month: filterString(f, "month"), StartMonth: filterString(f, "start_month"), EndMonth: filterString(f, "end_month"),
				ClientID: filterInt(f, "client_id"), Status: filterString(f, "status"),
				Page: page, PageSize: exportPageSize,
			})
		})
		if err != nil {
			return Table{}, err
		}
		return ProjectChurnTable(rows), nil
	}
	return Table{}, ErrUnknownReportType.With("report_type", req.ReportType)
}

// Export builds the report in full (all pages) and stores it as xlsx or csv.
func (s *Service) Export(ctx context.Context, req *ExportRequest) (*ExportResult, error) {
	if s.exports == nil {
		return nil, ErrExportNotConfigured
	}
	if req.Format == "" {
		req.Format = "xlsx"
	}
	if req.Format != "xlsx" && req.Format != "csv" {
		return nil, ErrUnsupportedFormat.With("format", req.Format)
	}
	t, err := s.exportTable(ctx, req)
	if err != nil {
		return nil, err
	}
	t = safeTable(t)
	var data []byte
	if req.Format == "xlsx" {
		if !req.IncludeCharts {
			t.Charts = nil
		}
		data, err = BuildXLSX(t)
	} else {
		data, err = BuildCSV(t)
	}
	if err != nil {
		return nil, err
	}
	if n, cerr := s.exports.Cleanup(ExportMaxAge); cerr != nil {
		s.log.Warn("report export cleanup failed", zap.Error(cerr))
	} else if n > 0 {
		s.log.Info("removed expired report exports", zap.Int("count", n))
	}
	name, err := s.exports.Save(req.ReportType, req.Format, data)
	if err != nil {
		return nil, err
	}
	return &ExportResult{FilePath: "/reports/download?name=" + url.QueryEscape(name), FileName: name, FileSize: len(data), CreatedAt: time.Now()}, nil
}
