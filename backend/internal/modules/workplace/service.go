package workplace

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrNotFound         = errors.New("workplace not found")
	ErrCompanyRequired  = errors.New("company_id is required")
	ErrCompanyNotFound  = errors.New("company not found")
	ErrCompanyImmutable = errors.New("the company of a workplace cannot be changed")
	ErrNameRequired     = errors.New("workplace name is required")
	ErrNameTooLong      = errors.New("workplace name is too long (max 100)")
	ErrAliasTooLong     = errors.New("workplace alias is too long (max 100)")
	ErrAddressTooLong   = errors.New("workplace address is too long (max 255)")
	ErrActiveRequired   = errors.New("is_active is required")
	ErrDuplicateName    = errors.New("a workplace with this name already exists in the company")
	ErrHasEmployees     = errors.New("workplace still has employees; deactivate it instead")
)

// normalized is a validated request: texts trimmed, is_active resolved.
type normalized struct {
	Name, Alias, Address string
	SortOrder            int
	IsActive             *bool
}

// normalize trims and length-checks the texts shared by create and update.
func normalize(req *SaveWorkplaceRequest) (*normalized, error) {
	n := &normalized{
		Name:      strings.TrimSpace(req.Name),
		Alias:     strings.TrimSpace(req.Alias),
		Address:   strings.TrimSpace(req.Address),
		SortOrder: req.SortOrder,
		IsActive:  req.IsActive,
	}
	switch {
	case n.Name == "":
		return nil, ErrNameRequired
	case utf8.RuneCountInString(n.Name) > maxNameLen:
		return nil, ErrNameTooLong
	case utf8.RuneCountInString(n.Alias) > maxAliasLen:
		return nil, ErrAliasTooLong
	case utf8.RuneCountInString(n.Address) > maxAddressLen:
		return nil, ErrAddressTooLong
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
