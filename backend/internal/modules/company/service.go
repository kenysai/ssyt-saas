package company

import (
	"context"
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var (
	ErrNotFound        = apperrors.CompanyNotFound
	ErrNameRequired    = apperrors.Def(http.StatusBadRequest, "COMPANY_NAME_REQUIRED", "公司名称不能为空")
	ErrInvalidName     = apperrors.Def(http.StatusBadRequest, "COMPANY_NAME_TOO_LONG", "公司名称不能超过 100 个字符").With("max", maxNameLen)
	ErrDuplicateName   = apperrors.Def(http.StatusConflict, "COMPANY_NAME_TAKEN", "公司名称已存在")
	ErrInvalidPrefix   = apperrors.Def(http.StatusBadRequest, "COMPANY_EMPLOYEE_NO_PREFIX_INVALID", "工号前缀只能是字母或数字，最多 20 位").With("max", maxPrefixLen)
	ErrInvalidWidth    = apperrors.Def(http.StatusBadRequest, "COMPANY_EMPLOYEE_NO_WIDTH_INVALID", "工号位数必须在 1 到 12 之间").With("min", 1, "max", maxWidth)
	ErrInvalidNext     = apperrors.Def(http.StatusBadRequest, "COMPANY_EMPLOYEE_NO_NEXT_INVALID", "下一个工号不能小于 0")
	ErrHasEmployees    = apperrors.Def(http.StatusConflict, "COMPANY_HAS_EMPLOYEES", "公司下还有员工，不能删除")
	ErrHasWorkplaces   = apperrors.Def(http.StatusConflict, "COMPANY_HAS_WORKPLACES", "公司下还有职场，请先删除职场")
	ErrIsSyncedCompany = apperrors.Def(http.StatusConflict, "COMPANY_IS_SYNCED", "企业微信同步的公司不能删除")
	// ErrEmployeeNoExhausted: every number the generator tried is taken (see NextFreeEmployeeNo).
	ErrEmployeeNoExhausted = apperrors.Def(http.StatusConflict, "COMPANY_EMPLOYEE_NO_EXHAUSTED", "找不到可用的工号，请调整工号规则")
)

const (
	maxNameLen   = 100
	maxPrefixLen = 20
	maxWidth     = 12
)

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context) ([]*Company, error) { return s.repo.List(ctx) }

func (s *Service) Create(ctx context.Context, req *SaveCompanyRequest) (*Company, error) {
	if err := ValidateRequest(req); err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, req)
}

func (s *Service) Update(ctx context.Context, id int, req *SaveCompanyRequest) (*Company, error) {
	if err := ValidateRequest(req); err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, id, req)
}

func (s *Service) Delete(ctx context.Context, id int) error { return s.repo.Delete(ctx, id) }
