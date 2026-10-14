package company

import (
	"context"
	"errors"
)

var (
	ErrNotFound        = errors.New("company not found")
	ErrNameRequired    = errors.New("company name is required")
	ErrInvalidName     = errors.New("company name is too long (max 100)")
	ErrDuplicateName   = errors.New("company name already exists")
	ErrInvalidPrefix   = errors.New("employee number prefix must be letters/digits, max 20 chars")
	ErrInvalidWidth    = errors.New("employee number width must be between 1 and 12")
	ErrInvalidNext     = errors.New("next employee number must be >= 0")
	ErrHasEmployees    = errors.New("company still has employees")
	ErrHasWorkplaces   = errors.New("company still has workplaces; delete them first")
	ErrIsSyncedCompany = errors.New("cannot delete the WeCom-synced company")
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
