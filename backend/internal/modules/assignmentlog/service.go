package assignmentlog

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
)

var (
	// ErrInvalidParam: a query parameter that is not what it should be (REQUEST_PARAM_INVALID {param}).
	ErrInvalidParam = apperrors.ParamInvalid
	ErrDateOrder    = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CHANGE_DATE_ORDER", "开始日期不能晚于结束日期")

	ErrRemarkRequired     = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CHANGE_REMARK_REQUIRED", "备注不能为空")
	ErrRemarkTooLong      = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CHANGE_REMARK_TOO_LONG", "备注不能超过 500 个字符").With("max", MaxRemarkLength)
	ErrAssignmentMismatch = apperrors.Def(http.StatusBadRequest, "ALLOCATION_CHANGE_ASSIGNMENT_MISMATCH", "该分配不属于此员工和项目")

	// Each "not found" has its own code, so the screen can say which of the three it was.
	ErrEmployeeNotFound   = apperrors.Def(http.StatusNotFound, "ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND", "员工不存在、已删除或不在你的权限范围内")
	ErrProjectNotFound    = apperrors.Def(http.StatusNotFound, "ALLOCATION_CHANGE_PROJECT_NOT_FOUND", "项目不存在")
	ErrAssignmentNotFound = apperrors.Def(http.StatusNotFound, "ALLOCATION_CHANGE_ASSIGNMENT_NOT_FOUND", "这条分配记录不存在")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// badParam is REQUEST_PARAM_INVALID for the query parameter name.
func badParam(name string) error { return apperrors.Param(name) }

// dayRange turns two Beijing calendar days (either may be empty) into the half-open instant range they cover:
// from 00:00 of the first day up to, not including, 00:00 of the day after the last. The business runs in Beijing
// time and the server in UTC, so the server's own midnight would be the wrong edge.
func dayRange(start, end string) (from, to *time.Time, err error) {
	parse := func(name, v string) (time.Time, error) {
		d, err := time.Parse("2006-01-02", v)
		if err != nil {
			return time.Time{}, badParam(name)
		}
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, bizdate.Zone), nil
	}
	if start != "" {
		t, err := parse("start_date", start)
		if err != nil {
			return nil, nil, err
		}
		from = &t
	}
	if end != "" {
		t, err := parse("end_date", end)
		if err != nil {
			return nil, nil, err
		}
		next := t.AddDate(0, 0, 1)
		to = &next
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, ErrDateOrder
	}
	return from, to, nil
}

// escapeLike makes a user's text match literally inside an ILIKE pattern (used with ESCAPE '\').
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func optionalID(name, v string) (*int, error) {
	if v == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return nil, badParam(name)
	}
	return &n, nil
}

func normalizeFilter(p ListParams) (*Filter, error) {
	f := &Filter{
		Project: strings.TrimSpace(p.Project), Employee: strings.TrimSpace(p.Employee),
		Operator: strings.TrimSpace(p.Operator), Remark: strings.TrimSpace(p.Remark),
		Sort: "occurred_at", Desc: true,
	}
	var err error
	if f.ProjectID, err = optionalID("project_id", p.ProjectID); err != nil {
		return nil, err
	}
	if f.EmployeeID, err = optionalID("employee_id", p.EmployeeID); err != nil {
		return nil, err
	}
	if p.Action != "" {
		valid := map[string]bool{}
		for _, a := range Actions {
			valid[string(a)] = true
		}
		for _, a := range strings.Split(p.Action, ",") {
			a = strings.TrimSpace(a)
			if !valid[a] {
				return nil, badParam("action")
			}
			f.Actions = append(f.Actions, Action(a))
		}
	}
	if f.From, f.To, err = dayRange(strings.TrimSpace(p.StartDate), strings.TrimSpace(p.EndDate)); err != nil {
		return nil, err
	}
	if p.HasRemark != "" {
		if f.HasRemark, err = strconv.ParseBool(p.HasRemark); err != nil {
			return nil, badParam("has_remark")
		}
	}
	switch p.Source {
	case "", "live", "backfill":
		f.Source = p.Source
	default:
		return nil, badParam("source")
	}
	switch p.Sort {
	case "":
	case "occurred_at", "effective_date":
		f.Sort = p.Sort
	default:
		return nil, badParam("sort")
	}
	switch p.Order {
	case "", "desc":
	case "asc":
		f.Desc = false
	default:
		return nil, badParam("order")
	}
	f.Page, f.PageSize = pagination.Normalize(p.Page, p.PageSize)
	return f, nil
}

// List returns a page of the change history, limited to the people the request may see.
func (s *Service) List(ctx context.Context, p ListParams) (*ListResponse, error) {
	f, err := normalizeFilter(p)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	return &ListResponse{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// AddRemark appends a remark to the history of a person (and optionally one of their projects or assignments).
// Remarks are only ever added: there is no editing or deleting.
func (s *Service) AddRemark(ctx context.Context, req *AddRemarkRequest, operator string) (*Item, error) {
	remark := strings.TrimSpace(req.Remark)
	if remark == "" {
		return nil, ErrRemarkRequired
	}
	if utf8.RuneCountInString(remark) > MaxRemarkLength {
		return nil, ErrRemarkTooLong
	}
	ok, err := s.repo.EmployeeVisible(ctx, req.EmployeeID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrEmployeeNotFound
	}
	projectID := req.ProjectID
	if projectID != 0 {
		exists, err := s.repo.ProjectExists(ctx, projectID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrProjectNotFound
		}
	}
	if req.AssignmentID != 0 {
		owner, project, found, err := s.repo.AssignmentOwner(ctx, req.AssignmentID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, ErrAssignmentNotFound
		}
		if owner != req.EmployeeID || (projectID != 0 && projectID != project) {
			return nil, ErrAssignmentMismatch
		}
		projectID = project
	}
	id, err := InsertID(ctx, s.repo.pool, Entry{
		Action: ActionRemark, EmployeeID: req.EmployeeID, ProjectID: projectID, AssignmentID: req.AssignmentID,
		Remark: remark, OperatorID: operator,
	})
	if err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, id)
}
