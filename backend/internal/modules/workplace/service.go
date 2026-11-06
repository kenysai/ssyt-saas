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
	ErrNotFound        = apperrors.WorkplaceNotFound
	ErrCompanyRequired = apperrors.Def(http.StatusBadRequest, "WORKPLACE_COMPANY_REQUIRED", "请选择所属公司")
	ErrCompanyNotFound = apperrors.Def(http.StatusBadRequest, "WORKPLACE_COMPANY_NOT_FOUND", "所选公司不存在")
	ErrClientRequired  = apperrors.Def(http.StatusBadRequest, "WORKPLACE_CLIENT_REQUIRED", "驻场职场需要选择所属客户")
	ErrClientNotFound  = apperrors.Def(http.StatusBadRequest, "WORKPLACE_CLIENT_NOT_FOUND", "所选客户不存在")
	ErrNameRequired    = apperrors.Def(http.StatusBadRequest, "WORKPLACE_NAME_REQUIRED", "职场名称不能为空")
	ErrNameTooLong     = apperrors.Def(http.StatusBadRequest, "WORKPLACE_NAME_TOO_LONG", "职场名称不能超过 100 个字符").With("max", maxNameLen)
	ErrInvalidType     = apperrors.Def(http.StatusBadRequest, "WORKPLACE_TYPE_INVALID", "职场类型只能是“我司”、“ISV”或“驻场”")
	ErrAddressTooLong  = apperrors.Def(http.StatusBadRequest, "WORKPLACE_ADDRESS_TOO_LONG", "职场地址不能超过 255 个字符").With("max", maxAddressLen)
	ErrActiveRequired  = apperrors.Required("is_active")
	ErrDuplicateName   = apperrors.Def(http.StatusConflict, "WORKPLACE_NAME_TAKEN", "已有同名职场")
	ErrHasEmployees    = apperrors.Def(http.StatusConflict, "WORKPLACE_HAS_EMPLOYEES", "职场下还有员工档案（含离职），不能删除，可以改为停用")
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

// ownerOf picks the owner a workplace of type typ must have: a company for own and isv, a client for onsite. The one
// the type does not use is ignored and cleared, so the shape of the row always matches its type.
func ownerOf(typ string, companyID, clientID *int) (*int, *int, error) {
	if typ == TypeOnsite {
		if clientID == nil || *clientID <= 0 {
			return nil, nil, ErrClientRequired
		}
		id := *clientID
		return nil, &id, nil
	}
	if companyID == nil || *companyID <= 0 {
		return nil, nil, ErrCompanyRequired
	}
	id := *companyID
	return &id, nil, nil
}

func (s *Service) Create(ctx context.Context, req *SaveWorkplaceRequest) (*Workplace, error) {
	n, err := normalize(req)
	if err != nil {
		return nil, err
	}
	typ := TypeOwn
	if n.Type != nil {
		typ = *n.Type
	}
	n.Type = &typ
	companyID, clientID, err := ownerOf(typ, req.CompanyID, req.ClientID)
	if err != nil {
		return nil, err
	}
	active := true
	if n.IsActive != nil {
		active = *n.IsActive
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
	return s.repo.Create(ctx, companyID, clientID, n, active)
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
	// The type decides the owner: an omitted one keeps the current type, an omitted owner keeps the current one of
	// that type. Switching to onsite therefore needs a client_id, and back to own/isv a company_id.
	typ := cur.Type
	if n.Type != nil {
		typ = *n.Type
	}
	n.Type = &typ
	companyID, clientID := req.CompanyID, req.ClientID
	if companyID == nil {
		companyID = cur.CompanyID
	}
	if clientID == nil {
		clientID = cur.ClientID
	}
	if companyID, clientID, err = ownerOf(typ, companyID, clientID); err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, id, companyID, clientID, n, *n.IsActive)
}

func (s *Service) Delete(ctx context.Context, id int) error { return s.repo.Delete(ctx, id) }
