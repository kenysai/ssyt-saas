package workplace

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

var (
	ErrNotFound         = errors.New("workplace not found")
	ErrCompanyRequired  = errors.New("company_id is required")
	ErrCompanyNotFound  = errors.New("company not found")
	ErrCompanyImmutable = errors.New("the company of a workplace cannot be changed")
	ErrNameRequired     = errors.New("workplace name is required")
	ErrNameTooLong      = errors.New("workplace name is too long (max 100)")
	ErrInvalidType      = errors.New("type must be own (我司) or isv (ISV)")
	ErrAddressTooLong   = errors.New("workplace address is too long (max 255)")
	ErrActiveRequired   = errors.New("is_active is required")
	ErrDuplicateName    = errors.New("a workplace with this name already exists in the company")
	ErrHasEmployees     = errors.New("workplace still has employees; deactivate it instead")
)

// normalized is a validated request: the name cleaned (textkey.Clean), the address trimmed, the type checked;
// nil = not sent.
type normalized struct {
	Name     string
	Address  *string
	Type     *string
	IsActive *bool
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
	switch {
	case n.Name == "":
		return nil, ErrNameRequired
	case utf8.RuneCountInString(n.Name) > maxNameLen:
		return nil, ErrNameTooLong
	case n.Address != nil && utf8.RuneCountInString(*n.Address) > maxAddressLen:
		return nil, ErrAddressTooLong
	case n.Type != nil && *n.Type != TypeOwn && *n.Type != TypeISV:
		return nil, ErrInvalidType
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
