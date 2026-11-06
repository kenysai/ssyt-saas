package settlement

import (
	"context"
	"time"

	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/employee"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Service prices a month of work one BU does for another. The facts come from the allocation module: a man-month is
// the same number the allocation pages report, so the settlement cannot count a month differently from them.
type Service struct {
	repo       *Repository
	allocation *allocation.Service
}

func NewService(repo *Repository, alloc *allocation.Service) *Service {
	return &Service{repo: repo, allocation: alloc}
}

// ClosedThrough is the latest closed month as YYYY-MM, empty when none has been closed. A change dated inside a
// closed month is still allowed - the next close writes the difference as an adjustment - and this is what a form
// needs to say so before it is saved.
func (s *Service) ClosedThrough(ctx context.Context) (string, error) {
	return s.repo.closedThrough(ctx)
}

// List returns every price with its history; the screen groups them by level.
func (s *Service) List(ctx context.Context) ([]*RateCard, error) { return s.repo.List(ctx) }

// Create appends a price from a date on. A price that was already in effect cannot be entered later: the months it
// would cover are behind us and a closed month must keep the rate it was closed with.
func (s *Service) Create(ctx context.Context, req *CreateRateCardRequest, createdBy string) (*RateCard, error) {
	if !knownLevel(req.BaseLevel) {
		return nil, ErrLevelInvalid
	}
	if req.MonthlyRate <= 0 {
		return nil, ErrRateInvalid
	}
	validFrom, err := parseValidFrom(req.ValidFrom)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, req.BaseLevel, req.MonthlyRate, validFrom, createdBy)
}

// knownLevel: the six levels of the employee module, whose strings are the ones employees.base_level holds.
func knownLevel(l string) bool {
	switch employee.BaseLevel(l) {
	case employee.LevelIntern, employee.LevelJunior, employee.LevelMid,
		employee.LevelSenior, employee.LevelStaff, employee.LevelExpert:
		return true
	}
	return false
}

// parseMonth reads the YYYY-MM of a settlement month: a day or a name is not an answer, the settlement is monthly.
func parseMonth(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, apperrors.Required("month")
	}
	month, err := time.Parse("2006-01", v)
	if err != nil {
		return time.Time{}, ErrMonthInvalid
	}
	return month, nil
}

// parseValidFrom reads the YYYY-MM-DD day a price starts on: it has no default, because "from when" is the whole
// meaning of the row.
func parseValidFrom(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, apperrors.Required("valid_from")
	}
	day, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, apperrors.Invalid("valid_from")
	}
	return day, nil
}
