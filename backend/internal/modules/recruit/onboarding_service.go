package recruit

import (
	"context"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

// OnboardingOverview is the pending-onboarding overview of the candidates the request may see.
func (s *Service) OnboardingOverview(ctx context.Context, f *OnboardingFilter) (*OnboardingPage, error) {
	switch {
	case f.Risk != "" && !onboardingRisks[f.Risk]:
		return nil, invalid("risk", "不支持的风险状态")
	case f.Sort != "" && !onboardingSorts[f.Sort]:
		return nil, invalid("sort", "不支持的排序方式")
	}
	if f.Sort == "" {
		f.Sort = defaultOnboardSort
	}
	if err := checkPage(f.Page); err != nil {
		return nil, err
	}
	f.PageSize = clampPageSize(f.PageSize, maxOnboardPS)
	rows, err := s.repo.OnboardingRows(ctx)
	if err != nil {
		return nil, err
	}
	return buildOnboardingPage(rows, *f, bizdate.Today(time.Now())), nil
}

// parseOnboardingDate reads a YYYY-MM-DD filter value.
func parseOnboardingDate(field, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	d, err := time.Parse(onboardingDateFmt, v)
	if err != nil {
		return nil, invalid(field, "日期格式应为 YYYY-MM-DD")
	}
	return &d, nil
}
