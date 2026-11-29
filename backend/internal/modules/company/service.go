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
	ErrHasEmployees    = apperrors.Def(http.StatusConflict, "COMPANY_HAS_EMPLOYEES", "公司下还有员工档案（含离职），不能删除")
	ErrHasWorkplaces   = apperrors.Def(http.StatusConflict, "COMPANY_HAS_WORKPLACES", "公司下还有职场，请先删除职场")
	ErrIsSyncedCompany = apperrors.Def(http.StatusConflict, "COMPANY_IS_SYNCED", "企业微信同步的公司不能删除")
	// Companies as the issuers of offers.
	ErrDisplayNameTooLong = apperrors.Def(http.StatusBadRequest, "COMPANY_DISPLAY_NAME_TOO_LONG", "对外展示名不能超过 128 个字符").With("max", maxDisplayNameLen)
	ErrHRPhoneTooLong     = apperrors.Def(http.StatusBadRequest, "COMPANY_HR_PHONE_TOO_LONG", "招聘联系电话不能超过 32 个字符").With("max", maxHRPhoneLen)
	ErrPayrollBankTooLong = apperrors.Def(http.StatusBadRequest, "COMPANY_OFFER_PAYROLL_BANK_TOO_LONG", "工资卡开户银行不能超过 64 个字符").With("max", maxPayrollBankLen)
	ErrInternshipTooLong  = apperrors.Def(http.StatusBadRequest, "COMPANY_OFFER_INTERNSHIP_CLAUSE_TOO_LONG", "见习期条款不能超过 500 个字符").With("max", maxInternshipLen)
	ErrDocumentsTooLong   = apperrors.Def(http.StatusBadRequest, "COMPANY_OFFER_DOCUMENTS_TOO_LONG", "报到须带材料不能超过 2000 个字符").With("max", maxDocumentsLen)
	ErrValidDaysInvalid   = apperrors.Def(http.StatusBadRequest, "COMPANY_OFFER_VALID_DAYS_INVALID", "Offer 有效天数必须在 1 到 90 之间").With("min", 1, "max", maxValidDays)
	ErrVersionConflict    = apperrors.Def(http.StatusConflict, "COMPANY_VERSION_CONFLICT", "公司资料已被其他操作更新，请刷新后重试")
	ErrInactiveNotDefault = apperrors.Def(http.StatusConflict, "COMPANY_INACTIVE_NOT_DEFAULT", "停用公司不能设为默认")
	// ErrWeComSyncedRequired: the switch in the company list sent no value.
	ErrWeComSyncedRequired = apperrors.Def(http.StatusBadRequest, "COMPANY_WECOM_SYNC_REQUIRED", "请提供是否同步企业微信")
	ErrDefaultNotDisable   = apperrors.Def(http.StatusConflict, "COMPANY_DEFAULT_NOT_DISABLE", "请先切换默认公司，再停用当前默认公司")
	ErrIsDefault           = apperrors.Def(http.StatusConflict, "COMPANY_IS_DEFAULT", "默认公司不能删除")
	ErrHasOffers           = apperrors.Def(http.StatusConflict, "COMPANY_HAS_OFFERS", "已被 Offer 引用的公司不能删除")
	// ErrEmployeeNoExhausted: every number the generator tried is taken (see NextFreeEmployeeNo).
	ErrEmployeeNoExhausted = apperrors.Def(http.StatusConflict, "COMPANY_EMPLOYEE_NO_EXHAUSTED", "找不到可用的工号，请调整工号规则")
)

const (
	maxNameLen   = 100
	maxPrefixLen = 20
	maxWidth     = 12

	maxDisplayNameLen = 128
	maxHRPhoneLen     = 32
	maxPayrollBankLen = 64
	maxInternshipLen  = 500
	maxDocumentsLen   = 2000
	maxValidDays      = 90
)

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// List returns the live companies; activeOnly keeps those that may still issue offers.
func (s *Service) List(ctx context.Context, activeOnly bool) ([]*Company, error) {
	return s.repo.List(ctx, activeOnly)
}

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

// SetDefault makes the company the one offers start from; a disabled company cannot be.
func (s *Service) SetDefault(ctx context.Context, id int) (*Company, error) {
	return s.repo.SetDefault(ctx, id)
}

// SetWeComSynced marks (or unmarks) the company whose employees WeCom mirrors. Only one company is marked at a time:
// marking another one clears it, and the outbound push takes its employees from the marked company only.
func (s *Service) SetWeComSynced(ctx context.Context, id int, synced bool) (*Company, error) {
	return s.repo.SetWeComSynced(ctx, id, synced)
}

// SetActive enables or disables issuing offers in the company's name; the default company cannot be disabled.
func (s *Service) SetActive(ctx context.Context, id int, active bool) (*Company, error) {
	return s.repo.SetActive(ctx, id, active)
}
