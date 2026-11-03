package recruit

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/modules/employee"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/jackc/pgx/v5"
)

const (
	maxEmployeeBaseCityLen = 50 // the employee form's limit
	defaultSalaryFrequency = "monthly"
)

// EmployeeCreator is what turning a candidate into an employee needs from the employee module (*employee.Service).
type EmployeeCreator interface {
	CreateWith(ctx context.Context, req *employee.CreateEmployeeRequest, changedBy string, opt employee.CreateOptions) (*employee.Employee, error)
	IsEmployeeInDepartments(ctx context.Context, employeeID int, deptIDs []int) bool
	LogSalaryRecordWritten(ctx context.Context, employeeID int, changedBy, remark string)
}

// SetEmployees gives the service the employee module (see Handler.WithEmployees).
func (s *Service) SetEmployees(e EmployeeCreator) { s.employees = e }

// ---------------------------------------------------------------- rules (no database)

// draftUsable says which of the offer's references the employee form would accept.
type draftUsable struct{ Company, Workplace, Project bool }

// buildDraft maps the candidate and the accepted offer onto the employee form. A value that cannot be taken
// is left out and named in the second result.
func buildDraft(c *linkRow, o *hireOffer, u draftUsable) (EmployeeDraft, []DroppedField) {
	d := EmployeeDraft{Name: c.Name}
	dropped := []DroppedField{}
	if !IsPlaceholderPhone(c.Phone) {
		d.Phone = NormalizePhone(c.Phone)
	}
	if c.Email != nil {
		d.Email = *c.Email
	}
	d.Position = o.Position
	if d.Position == "" {
		d.Position = c.JobTitle
	}
	if u.Company {
		id := o.CompanyID
		d.CompanyID = &id
	} else {
		dropped = append(dropped, DroppedField{"company_id", "company_unavailable"})
	}
	if o.WorkplaceID != nil {
		if u.Company && u.Workplace {
			id := *o.WorkplaceID
			d.WorkplaceID = &id
		} else {
			dropped = append(dropped, DroppedField{"workplace_id", "workplace_unavailable"})
		}
	}
	city := textkey.Clean(o.Base)
	if city == "" && c.BaseCity != defaultCity {
		city = textkey.Clean(c.BaseCity)
	}
	if utf8.RuneCountInString(city) > maxEmployeeBaseCityLen {
		dropped = append(dropped, DroppedField{"base_city", "base_city_too_long"})
		city = ""
	}
	d.BaseCity = city
	if o.OnboardDate != nil {
		d.HireDate = o.OnboardDate.Format("2006-01-02")
	}
	if c.ProjectID != nil {
		if u.Project {
			id := *c.ProjectID
			d.ProjectID = &id
		} else {
			dropped = append(dropped, DroppedField{"project_id", "project_unavailable"})
		}
	}
	return d, dropped
}

// defaultMarkOnboarded: a 待入职 candidate whose onboarding date has come (Beijing date) is marked 已入职 by default.
func defaultMarkOnboarded(status Status, onboard *time.Time, now time.Time) bool {
	return status == StatusPendingOnboard && onboard != nil && !onboard.After(bizdate.Today(now))
}

// maskMatches keeps the identity of the employees the requester may see and strips it from the others.
func (s *Service) maskMatches(ctx context.Context, ms []DuplicateMatch, scope EmployeeScope) []DuplicateMatch {
	for i := range ms {
		if !s.employeeVisible(ctx, scope, ms[i].EmployeeID) {
			ms[i] = DuplicateMatch{Reasons: ms[i].Reasons, Block: ms[i].Block}
		}
	}
	return ms
}

// employeeVisible: the employee is inside the requester's employee data scope.
func (s *Service) employeeVisible(ctx context.Context, scope EmployeeScope, id int) bool {
	return !scope.Limited || s.employees.IsEmployeeInDepartments(ctx, id, scope.DeptIDs)
}

// ---------------------------------------------------------------- reading

// checkLinkEligible is the rule of who may be turned into an employee (see EmployeeLinkInfo.Eligible); it
// returns the accepted offer the record is made from.
func (s *Service) checkLinkEligible(ctx context.Context, q Querier, row *linkRow, scope EmployeeScope) (*hireOffer, error) {
	if row.Scope != ScopePipeline || (row.Status != StatusPendingOnboard && row.Status != StatusOnboarded) {
		return nil, ErrEmployeeStatusNotEligible
	}
	if row.EmployeeID != nil {
		brief, err := s.repo.employeeBrief(ctx, q, *row.EmployeeID)
		if err != nil {
			return nil, err
		}
		if brief != nil && !brief.Deleted {
			if s.employeeVisible(ctx, scope, brief.ID) {
				return nil, &detailedError{Err: ErrEmployeeAlreadyLinked, Message: ErrEmployeeAlreadyLinked.Error(),
					Details: map[string]any{"employee_id": brief.ID}}
			}
			return nil, ErrEmployeeAlreadyLinked
		}
	}
	offer, err := s.repo.acceptedOffer(ctx, q, row.ID)
	if err != nil {
		return nil, err
	}
	if offer == nil {
		return nil, ErrEmployeeNoAcceptedOffer
	}
	return offer, nil
}

// EmployeeLink is GET /candidates/:id/employee-link.
func (s *Service) EmployeeLink(ctx context.Context, id int, scope EmployeeScope) (*EmployeeLinkInfo, error) {
	q := Querier(s.repo.pool)
	row, err := s.repo.linkRow(ctx, q, id)
	if err != nil {
		return nil, err
	}
	info := &EmployeeLinkInfo{}
	if row.EmployeeID != nil {
		brief, err := s.repo.employeeBrief(ctx, q, *row.EmployeeID)
		if err != nil {
			return nil, err
		}
		if brief != nil && !brief.Deleted {
			info.Linked = true
			if s.employeeVisible(ctx, scope, brief.ID) {
				info.Employee = &LinkedEmployee{ID: brief.ID, EmployeeNo: brief.No, Name: brief.Name, Status: brief.Status}
			}
		} else {
			info.Stale = true
		}
	}
	if _, err := s.checkLinkEligible(ctx, q, row, scope); err != nil {
		sentinel := err
		var de *detailedError
		if errors.As(err, &de) {
			sentinel = de.Err
		}
		code := linkErrorCode(sentinel)
		if code == "" { // a database error is not "not eligible"
			return nil, err
		}
		info.Reason = &code
		return info, nil
	}
	info.Eligible = true
	return info, nil
}

// EmployeeDraft is GET /candidates/:id/employee-draft. canSensitive: the requester may write HR profiles, so
// the offer's pay is part of the answer.
func (s *Service) EmployeeDraft(ctx context.Context, id int, scope EmployeeScope, canSensitive bool) (*EmployeeDraftResponse, error) {
	q := Querier(s.repo.pool)
	row, err := s.repo.linkRow(ctx, q, id)
	if err != nil {
		return nil, err
	}
	offer, err := s.checkLinkEligible(ctx, q, row, scope)
	if err != nil {
		return nil, err
	}
	var u draftUsable
	if u.Company, err = s.repo.companyUsable(ctx, q, offer.CompanyID); err != nil {
		return nil, err
	}
	if offer.WorkplaceID != nil && u.Company {
		if u.Workplace, err = s.repo.workplaceUsable(ctx, q, *offer.WorkplaceID); err != nil {
			return nil, err
		}
	}
	if row.ProjectID != nil {
		if u.Project, err = s.repo.projectUsable(ctx, q, *row.ProjectID); err != nil {
			return nil, err
		}
	}
	draft, dropped := buildDraft(row, offer, u)
	matches, err := s.duplicates(ctx, q, row, offer.CompanyID, scope)
	if err != nil {
		return nil, err
	}
	resp := &EmployeeDraftResponse{
		Draft: draft, Dropped: dropped, Matches: matches, OfferID: offer.ID, CandidateStatus: row.Status,
		DefaultMarkOnboarded: defaultMarkOnboarded(row.Status, offer.OnboardDate, time.Now()),
	}
	if canSensitive && offer.SalaryValue != nil {
		sal := &DraftSalary{Value: *offer.SalaryValue, Frequency: defaultSalaryFrequency}
		if offer.OnboardDate != nil {
			d := offer.OnboardDate.Format("2006-01-02")
			sal.EffectiveDate = &d
		}
		resp.Salary = sal
	}
	return resp, nil
}

// duplicates finds the live employees that may be the candidate, masked to the requester's employee scope.
func (s *Service) duplicates(ctx context.Context, q Querier, row *linkRow, companyID int, scope EmployeeScope) ([]DuplicateMatch, error) {
	subject := linkSubject{Name: row.Name, CompanyID: companyID}
	if !IsPlaceholderPhone(row.Phone) {
		subject.Phone = NormalizePhone(row.Phone)
	}
	if row.Email != nil {
		subject.Email = *row.Email
	}
	emps, err := s.repo.duplicateCandidates(ctx, q, subject)
	if err != nil {
		return nil, err
	}
	ms := findDuplicates(subject, emps)
	if ms == nil {
		ms = []DuplicateMatch{}
	}
	return s.maskMatches(ctx, ms, scope), nil
}

// ---------------------------------------------------------------- writing

// duplicateError is the 409 of matches the user has to deal with.
func duplicateError(sentinel error, ms []DuplicateMatch) error {
	return &detailedError{Err: sentinel, Message: sentinel.Error(), Details: map[string]any{"matches": ms}}
}

func employeeEvent(id int, actor Actor, content, from, to string) TimelineEvent {
	return TimelineEvent{CandidateID: id, Type: EventEmployeeLinked, Content: content, From: from, To: to, Operator: &actor.ID}
}

// markOnboarded moves a 待入职 candidate to 已入职 (nothing happens for any other status).
func (s *Service) markOnboarded(ctx context.Context, tx pgx.Tx, row *candidateRow, actor Actor, content string) error {
	if row.Status != StatusPendingOnboard {
		return nil
	}
	_, err := s.applyStatus(ctx, tx, row, StatusChange{To: StatusOnboarded}, statusOpts{Operator: &actor.ID, Content: content})
	return err
}

// CreateEmployee is POST /candidates/:id/create-employee: the employee, the link on the candidate, the
// timeline event and the optional status change and pay are written in one transaction. The candidate row is
// locked first (before the company row the employee service locks), the order the offers use.
func (s *Service) CreateEmployee(ctx context.Context, actor Actor, id int, in *CreateEmployeeInput, scope EmployeeScope, canSensitive bool) (*CreateEmployeeResult, error) {
	if in.WriteSalary && !canSensitive {
		return nil, ErrEmployeeSalaryForbidden
	}
	req := in.CreateEmployeeRequest
	req.EmployeeNo = "" // always generated from the company's rule
	var (
		row    *candidateRow
		offer  *hireOffer
		oldNo  string
		wrote  bool
		status Status
	)
	emp, err := s.employees.CreateWith(ctx, &req, actor.ID, employee.CreateOptions{
		AuditRemark: fmt.Sprintf("Employee created from recruit candidate #%d", id),
		BeforeInsert: func(ctx context.Context, tx pgx.Tx) error {
			var err error
			if row, err = s.repo.LockCandidate(ctx, tx, id, stateLive); err != nil {
				return err
			}
			link, err := s.repo.linkRow(ctx, tx, id)
			if err != nil {
				return err
			}
			if offer, err = s.checkLinkEligible(ctx, tx, link, scope); err != nil {
				return err
			}
			if link.EmployeeID != nil { // the one it pointed at was deleted: the new record replaces it
				if old, err := s.repo.employeeBrief(ctx, tx, *link.EmployeeID); err != nil {
					return err
				} else if old != nil {
					oldNo = old.No
				}
			}
			companyID := offer.CompanyID
			if req.CompanyID != nil {
				companyID = *req.CompanyID
			}
			ms, err := s.duplicates(ctx, tx, link, companyID, scope)
			if err != nil {
				return err
			}
			switch {
			case hasBlock(ms):
				return duplicateError(ErrEmployeeDuplicate, ms)
			case len(ms) > 0 && !in.ConfirmDuplicates:
				return duplicateError(ErrEmployeeDuplicateConfirm, ms)
			}
			return nil
		},
		AfterInsert: func(ctx context.Context, tx pgx.Tx, emp *employee.Employee) error {
			if err := s.repo.setEmployee(ctx, tx, id, &emp.ID); err != nil {
				return err
			}
			if err := s.repo.AddTimelineEvent(ctx, tx, employeeEvent(id, actor, "创建员工档案", oldNo, emp.EmployeeNo)); err != nil {
				return err
			}
			if in.MarkOnboarded {
				if err := s.markOnboarded(ctx, tx, row, actor, "创建员工档案时标记为已入职"); err != nil {
					return err
				}
			}
			if in.WriteSalary && offer.SalaryValue != nil {
				onboard := time.Now()
				if offer.OnboardDate != nil {
					onboard = *offer.OnboardDate
				}
				if err := employee.InsertSalaryRecordTx(ctx, tx, &employee.SalaryRecord{
					EmployeeID: emp.ID, Salary: float64(*offer.SalaryValue), SalaryFrequency: defaultSalaryFrequency,
					EffectiveDate: onboard, Reason: fmt.Sprintf("来自招聘候选人 #%d 的 offer", id), CreatedBy: actor.ID,
				}); err != nil {
					return fmt.Errorf("write the offer's pay as the onboarding salary: %w", err)
				}
				wrote = true
			}
			status = row.Status
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	if wrote {
		s.employees.LogSalaryRecordWritten(ctx, emp.ID, actor.ID, fmt.Sprintf("新增入职薪资记录（来自招聘候选人 #%d）", id))
	}
	return &CreateEmployeeResult{Employee: emp, CandidateStatus: status, Linked: true}, nil
}

// LinkEmployee is POST /candidates/:id/link-employee: the candidate is tied to an employee that already exists.
// The employee is not changed.
func (s *Service) LinkEmployee(ctx context.Context, actor Actor, id int, in *LinkEmployeeInput, scope EmployeeScope) (*LinkResult, error) {
	var res *LinkResult
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateLive)
		if err != nil {
			return err
		}
		link, err := s.repo.linkRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err = s.checkLinkEligible(ctx, tx, link, scope); err != nil {
			return err
		}
		emp, err := s.repo.employeeBrief(ctx, tx, in.EmployeeID)
		if err != nil {
			return err
		}
		if emp == nil || emp.Deleted || !s.employeeVisible(ctx, scope, emp.ID) {
			return employee.ErrEmployeeNotFound
		}
		if held, err := s.repo.employeeHeldByOther(ctx, tx, emp.ID, id); err != nil {
			return err
		} else if held {
			return ErrEmployeeTaken
		}
		oldNo := ""
		if link.EmployeeID != nil { // a deleted employee it pointed at
			if old, err := s.repo.employeeBrief(ctx, tx, *link.EmployeeID); err != nil {
				return err
			} else if old != nil {
				oldNo = old.No
			}
		}
		if err := s.repo.setEmployee(ctx, tx, id, &emp.ID); err != nil {
			return err
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, employeeEvent(id, actor, "关联到现有员工", oldNo, emp.No)); err != nil {
			return err
		}
		if in.MarkOnboarded {
			if err := s.markOnboarded(ctx, tx, row, actor, "关联员工档案时标记为已入职"); err != nil {
				return err
			}
		}
		res = &LinkResult{
			Employee:        LinkedEmployee{ID: emp.ID, EmployeeNo: emp.No, Name: emp.Name, Status: emp.Status},
			CandidateStatus: row.Status, Linked: true,
		}
		return nil
	})
	return res, err
}

// UnlinkEmployee is DELETE /candidates/:id/employee-link. It only clears the link (no employee is deleted, the
// status stays); a candidate without a link is left as it is. It returns the employee that was linked (0 = none).
func (s *Service) UnlinkEmployee(ctx context.Context, actor Actor, id int) (employeeID int, err error) {
	err = s.repo.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.repo.LockCandidate(ctx, tx, id, stateLive); err != nil {
			return err
		}
		link, err := s.repo.linkRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if link.EmployeeID == nil {
			return nil
		}
		no := ""
		if old, err := s.repo.employeeBrief(ctx, tx, *link.EmployeeID); err != nil {
			return err
		} else if old != nil {
			no = old.No
		}
		if err := s.repo.setEmployee(ctx, tx, id, nil); err != nil {
			return err
		}
		employeeID = *link.EmployeeID
		return s.repo.AddTimelineEvent(ctx, tx, employeeEvent(id, actor, "取消关联员工档案", no, ""))
	})
	return employeeID, err
}
