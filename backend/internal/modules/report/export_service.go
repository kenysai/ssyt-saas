package report

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"go.uber.org/zap"
)

// ExportMaxAge is how long generated export files are kept.
const ExportMaxAge = 24 * time.Hour

// exportPageSize is the internal page size used to pull full data sets.
const exportPageSize = 1000

var (
	ErrUnknownReportType   = errors.New("unknown report type")
	ErrUnsupportedFormat   = errors.New("unsupported export format")
	ErrExportNotConfigured = errors.New("export store not configured")
)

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
	case "recruitment_funnel":
		rows, err := s.AllRecruitmentFunnel(ctx, filterInt(f, "department_id"), filterString(f, "status"))
		if err != nil {
			return Table{}, err
		}
		out := make([]RecruitmentFunnelExportRow, len(rows))
		for i, r := range rows {
			out[i] = RecruitmentFunnelExportRow{JobID: r.JobID, JobTitle: r.JobTitle, DepartmentName: deref(r.DepartmentName), Status: r.Status,
				Headcount: r.Headcount, FilledCount: r.FilledCount, CandidatesNew: r.CandidatesNew, CandidatesScreening: r.CandidatesScreening,
				CandidatesInterview: r.CandidatesInterview, CandidatesOffered: r.CandidatesOffered, CandidatesHired: r.CandidatesHired,
				CandidatesRejected: r.CandidatesRejected, ConversionRate: r.ConversionRate}
		}
		return RecruitmentFunnelTable(out), nil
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
	}
	return Table{}, fmt.Errorf("%w: %s", ErrUnknownReportType, req.ReportType)
}

// AllRecruitmentFunnel returns every funnel row matching the filters.
func (s *Service) AllRecruitmentFunnel(ctx context.Context, departmentID int, status string) ([]RecruitmentFunnelReport, error) {
	return fetchAll(func(page int) (*Paged[RecruitmentFunnelReport], error) {
		return s.GetRecruitmentFunnel(ctx, &RecruitmentFunnelFilter{DepartmentID: departmentID, Status: status, Page: page, PageSize: exportPageSize})
	})
}

// FunnelInsightInputs loads the funnel rows the AI summary is based on.
func (s *Service) FunnelInsightInputs(ctx context.Context, departmentID int, status string) ([]FunnelInsightInput, error) {
	rows, err := s.AllRecruitmentFunnel(ctx, departmentID, status)
	if err != nil {
		return nil, err
	}
	out := make([]FunnelInsightInput, len(rows))
	for i, r := range rows {
		out[i] = FunnelInsightInput{JobTitle: r.JobTitle, Department: deref(r.DepartmentName), Status: r.Status, Headcount: r.Headcount,
			Filled: r.FilledCount, New: r.CandidatesNew, Screening: r.CandidatesScreening, Interview: r.CandidatesInterview,
			Offered: r.CandidatesOffered, Hired: r.CandidatesHired, Rejected: r.CandidatesRejected, ConversionRate: r.ConversionRate}
	}
	return out, nil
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
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, req.Format)
	}
	t, err := s.exportTable(ctx, req)
	if err != nil {
		return nil, err
	}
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
