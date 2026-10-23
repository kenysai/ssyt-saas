package workplace

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

var (
	ErrNotFound         = apperrors.WorkplaceNotFound
	ErrCompanyRequired  = apperrors.Def(http.StatusBadRequest, "WORKPLACE_COMPANY_REQUIRED", "请选择所属公司")
	ErrCompanyNotFound  = apperrors.Def(http.StatusBadRequest, "WORKPLACE_COMPANY_NOT_FOUND", "所选公司不存在")
	ErrCompanyImmutable = apperrors.Def(http.StatusBadRequest, "WORKPLACE_COMPANY_IMMUTABLE", "职场的所属公司不能修改")
	ErrNameRequired     = apperrors.Def(http.StatusBadRequest, "WORKPLACE_NAME_REQUIRED", "职场名称不能为空")
	ErrNameTooLong      = apperrors.Def(http.StatusBadRequest, "WORKPLACE_NAME_TOO_LONG", "职场名称不能超过 100 个字符").With("max", maxNameLen)
	ErrInvalidType      = apperrors.Def(http.StatusBadRequest, "WORKPLACE_TYPE_INVALID", "职场类型只能是“我司”、“ISV”或“驻场”")
	ErrAddressTooLong   = apperrors.Def(http.StatusBadRequest, "WORKPLACE_ADDRESS_TOO_LONG", "职场地址不能超过 255 个字符").With("max", maxAddressLen)
	ErrActiveRequired   = apperrors.Required("is_active")
	ErrDuplicateName    = apperrors.Def(http.StatusConflict, "WORKPLACE_NAME_TAKEN", "该公司下已有同名职场")
	ErrHasEmployees     = apperrors.Def(http.StatusConflict, "WORKPLACE_HAS_EMPLOYEES", "职场下还有员工，不能删除，可以改为停用")
)

// What an offer takes over from a workplace.
var (
	ErrOfferSalaryStructureTooLong = apperrors.Def(http.StatusBadRequest, "WORKPLACE_OFFER_SALARY_STRUCTURE_TOO_LONG", "Offer 默认薪资结构不能超过 500 个字符").With("max", maxOfferSalaryStructureLen)
	ErrOfferSocialInsuranceTooLong = apperrors.Def(http.StatusBadRequest, "WORKPLACE_OFFER_SOCIAL_INSURANCE_TOO_LONG", "Offer 默认社保公积金说明不能超过 1000 个字符").With("max", maxOfferSocialInsuranceNoteLen)
)

// normalized is a validated request: the name cleaned (textkey.Clean), the address trimmed, the type checked;
// nil = not sent.
type normalized struct {
	Name                     string
	Address                  *string
	Type                     *string
	IsActive                 *bool
	OfferSalaryStructure     *string
	OfferSocialInsuranceNote *string
}

// normalize cleans and checks the fields shared by create and update.
func normalize(req *SaveWorkplaceRequest) (*normalized, error) {
	n := &normalized{
		Name:     textkey.Clean(req.Name),
		Type:     req.Type,
		IsActive: req.IsActive,
	}
	if req.Address != nil {
		address := strings.TrimSpace(*req.Address)
		n.Address = &address
	}
	if req.OfferSalaryStructure != nil {
		v := strings.TrimSpace(*req.OfferSalaryStructure)
		n.OfferSalaryStructure = &v
	}
	if req.OfferSocialInsuranceNote != nil {
		v := strings.TrimSpace(*req.OfferSocialInsuranceNote)
		n.OfferSocialInsuranceNote = &v
	}
	switch {
	case n.Name == "":
		return nil, ErrNameRequired
	case utf8.RuneCountInString(n.Name) > maxNameLen:
		return nil, ErrNameTooLong
	case n.Address != nil && utf8.RuneCountInString(*n.Address) > maxAddressLen:
		return nil, ErrAddressTooLong
	case n.Type != nil && *n.Type != TypeOwn && *n.Type != TypeISV && *n.Type != TypeOnsite:
		return nil, ErrInvalidType
	case n.OfferSalaryStructure != nil && utf8.RuneCountInString(*n.OfferSalaryStructure) > maxOfferSalaryStructureLen:
		return nil, ErrOfferSalaryStructureTooLong
	case n.OfferSocialInsuranceNote != nil && utf8.RuneCountInString(*n.OfferSocialInsuranceNote) > maxOfferSocialInsuranceNoteLen:
		return nil, ErrOfferSocialInsuranceTooLong
	}
	return n, nil
}

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, f Filter) ([]*Workplace, error) {
	f.Query = strings.TrimSpace(f.Query)
	return s.repo.List(ctx, f)
}

func (s *Service) Create(ctx context.Context, req *SaveWorkplaceRequest) (*Workplace, error) {
	n, err := normalize(req)
	if err != nil {
		return nil, err
	}
	if req.CompanyID == nil || *req.CompanyID <= 0 {
		return nil, ErrCompanyRequired
	}
	active := true
	if n.IsActive != nil {
		active = *n.IsActive
	}
	if n.Type == nil {
		own := TypeOwn
		n.Type = &own
	}
	if n.Address == nil {
		none := ""
		n.Address = &none
	}
	if n.OfferSalaryStructure == nil {
		none := ""
		n.OfferSalaryStructure = &none
	}
	if n.OfferSocialInsuranceNote == nil {
		none := ""
		n.OfferSocialInsuranceNote = &none
	}
	return s.repo.Create(ctx, *req.CompanyID, n, active)
}

func (s *Service) Update(ctx context.Context, id int, req *SaveWorkplaceRequest) (*Workplace, error) {
	n, err := normalize(req)
	if err != nil {
		return nil, err
	}
	if n.IsActive == nil {
		return nil, ErrActiveRequired
	}
	cur, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.CompanyID != nil && *req.CompanyID != cur.CompanyID {
		return nil, ErrCompanyImmutable
	}
	return s.repo.Update(ctx, id, n, *n.IsActive)
}

func (s *Service) Delete(ctx context.Context, id int) error { return s.repo.Delete(ctx, id) }
