package report

import (
	"context"
	"math"
	"sort"
	"time"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
)

// Service builds the read-only reports. Allocation numbers come from the
// allocation module (single source of the per-month algorithm).
type Service struct {
	repo    *Repository
	alloc   *allocation.Service
	log     *zap.Logger
	exports *ExportStore
}

func NewService(repo *Repository, alloc *allocation.Service, log *zap.Logger) *Service {
	if log == nil {
		log = zap.NewNop()
	}
	return &Service{repo: repo, alloc: alloc, log: log}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func newPaged[T any](all []T, page, pageSize int) *Paged[T] {
	page, pageSize = pagination.Normalize(page, pageSize)
	total := len(all)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]T, 0, end-start)
	items = append(items, all[start:end]...)
	return &Paged[T]{Items: items, Total: total, Page: page, PageSize: pageSize, TotalPages: (total + pageSize - 1) / pageSize}
}

// GetEmployeeAllocation returns the allocation report for a month or month range.
// Range errors are the allocation module's sentinels (ErrMonth*/ErrRange*).
func (s *Service) GetEmployeeAllocation(ctx context.Context, f *EmployeeAllocationFilter) (*Paged[EmployeeAllocationReport], error) {
	months, err := allocation.ParseMonthRange(f.Month, f.StartMonth, f.EndMonth)
	if err != nil {
		return nil, err
	}
	rows, err := s.alloc.GetMonthlyAllocations(ctx, months)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.EmployeeID)
	}
	meta, err := s.repo.EmployeeMetaByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	startStr := months[0].Format("2006-01")
	endStr := months[len(months)-1].Format("2006-01")
	reports := make([]EmployeeAllocationReport, 0, len(rows))
	for _, r := range rows {
		m := meta[r.EmployeeID]
		if f.EmployeeID > 0 && r.EmployeeID != f.EmployeeID {
			continue
		}
		if f.DepartmentID > 0 && (m.DepartmentID == nil || *m.DepartmentID != f.DepartmentID) {
			continue
		}
		projects := make([]ProjectRef, 0, len(r.Projects))
		for _, p := range r.Projects {
			projects = append(projects, ProjectRef{ProjectID: p.ProjectID, ProjectName: p.ProjectName, Allocation: p.Percentage})
		}
		abnormal := make([]AbnormalMonthItem, 0, len(r.AbnormalMonths))
		for _, a := range r.AbnormalMonths {
			abnormal = append(abnormal, AbnormalMonthItem{Month: a.Month, TotalAllocation: a.TotalPct})
		}
		if len(months) == 1 && !r.IsValid {
			abnormal = append(abnormal, AbnormalMonthItem{Month: startStr, TotalAllocation: r.TotalPct})
		}
		reports = append(reports, EmployeeAllocationReport{
			EmployeeID:      r.EmployeeID,
			EmployeeName:    r.EmployeeName,
			EmployeeNo:      m.EmployeeNo,
			DepartmentName:  m.DepartmentName,
			TotalAllocation: r.TotalPct,
			ProjectCount:    len(projects),
			Projects:        projects,
			IsValid:         r.IsValid,
			Month:           startStr,
			PeriodStart:     startStr,
			PeriodEnd:       endStr,
			Months:          r.Months,
			AbnormalMonths:  abnormal,
		})
	}
	sort.SliceStable(reports, func(i, j int) bool {
		if reports[i].EmployeeName != reports[j].EmployeeName {
			return reports[i].EmployeeName < reports[j].EmployeeName
		}
		return reports[i].EmployeeID < reports[j].EmployeeID
	})
	return newPaged(reports, f.Page, f.PageSize), nil
}

func (s *Service) GetProjectSummary(ctx context.Context, f *ProjectSummaryFilter) (*Paged[ProjectSummaryReport], error) {
	rows, err := s.repo.ListProjectSummary(ctx, f)
	if err != nil {
		return nil, err
	}
	return newPaged(rows, f.Page, f.PageSize), nil
}

// GetDepartmentSummary returns departments in tree order (parent before children) with depth.
func (s *Service) GetDepartmentSummary(ctx context.Context, page, pageSize int) (*Paged[DepartmentSummaryReport], error) {
	rows, err := s.repo.ListDepartmentSummary(ctx)
	if err != nil {
		return nil, err
	}
	return newPaged(orderDepartments(rows), page, pageSize), nil
}

// orderDepartments sorts rows (already in sort_order, name order) into tree order with depth.
func orderDepartments(rows []deptRow) []DepartmentSummaryReport {
	byParent := map[int][]int{} // parent id (0 = none) -> indexes in rows order
	for i, r := range rows {
		p := 0
		if r.ParentID != nil {
			p = *r.ParentID
		}
		byParent[p] = append(byParent[p], i)
	}
	out := make([]DepartmentSummaryReport, 0, len(rows))
	seen := map[int]bool{}
	var walk func(parent, depth int)
	walk = func(parent, depth int) {
		for _, i := range byParent[parent] {
			r := rows[i]
			if seen[r.ID] {
				continue
			}
			r.Report.Depth = depth
			out = append(out, r.Report)
			seen[r.ID] = true
			walk(r.ID, depth+1)
		}
	}
	walk(0, 0)
	// Orphans (parent missing or deleted, or cycles): shown as roots.
	for _, r := range rows {
		if !seen[r.ID] {
			r.Report.Depth = 0
			out = append(out, r.Report)
			seen[r.ID] = true
			walk(r.ID, 1)
		}
	}
	return out
}

// GetMonthlyTrend computes metric per month of [start, end] (max 12 months).
func (s *Service) GetMonthlyTrend(ctx context.Context, metric, startMonth, endMonth string) (*MonthlyTrendReport, error) {
	if startMonth == "" || endMonth == "" {
		return nil, allocation.ErrRangeRequired
	}
	months, err := allocation.ParseMonthRange("", startMonth, endMonth)
	if err != nil {
		return nil, err
	}
	// a department-scoped request can follow the headcount of its departments; the other measures belong to no
	// department and cannot be limited to one
	if _, scoped := datascope.From(ctx); scoped && metric != MetricActiveEmployees {
		return nil, apperrors.Forbidden
	}
	data := make([]MonthlyTrendPoint, 0, len(months))
	var total float64
	for _, m := range months {
		var v int
		switch metric {
		case MetricAllocationIssues:
			res, err := s.alloc.ValidateMonthlyAllocations(ctx, []time.Time{m})
			if err != nil {
				return nil, err
			}
			v = res.InvalidCount
		case MetricActiveEmployees, MetricActiveProjects, MetricNewCandidates, MetricHiredCount:
			if v, err = s.repo.CountMetric(ctx, metric, m); err != nil {
				return nil, err
			}
		default:
			return nil, ErrInvalidMetric
		}
		data = append(data, MonthlyTrendPoint{Month: m.Format("2006-01"), Value: float64(v)})
		total += float64(v)
	}
	trend := "stable"
	if n := len(data); n >= 2 {
		recent, prev := data[n-1].Value, data[n-2].Value
		if recent > prev*1.05 {
			trend = "up"
		} else if recent < prev*0.95 {
			trend = "down"
		}
	}
	return &MonthlyTrendReport{Metric: metric, Data: data, Total: total, Average: round2(total / float64(len(data))), Trend: trend}, nil
}

func (s *Service) GetDashboard(ctx context.Context) (*DashboardResponse, error) {
	_, scoped := datascope.From(ctx)
	stats, err := s.repo.DashboardStats(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := s.repo.AllocationSummary(ctx)
	if err != nil {
		return nil, err
	}
	if scoped {
		// what belongs to no department cannot be limited to one: it is left out
		return &DashboardResponse{Scoped: true, Stats: stats, AllocationSummary: summary,
			ProjectStatusDistribution: []StatusCount{}, RecruitmentPipeline: []StatusCount{}}, nil
	}
	attention, err := s.repo.DashboardAttention(ctx, bizdate.Today(time.Now()))
	if err != nil {
		return nil, err
	}
	projects, err := s.repo.ProjectStatusDistribution(ctx)
	if err != nil {
		return nil, err
	}
	pipeline, err := s.repo.RecruitmentPipeline(ctx)
	if err != nil {
		return nil, err
	}
	return &DashboardResponse{Stats: stats, Attention: attention, AllocationSummary: summary, ProjectStatusDistribution: projects, RecruitmentPipeline: pipeline}, nil
}
