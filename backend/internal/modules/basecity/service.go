package basecity

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

var (
	ErrNotFound       = errors.New("base city not found")
	ErrNameRequired   = errors.New("city name is required")
	ErrNameTooLong    = errors.New("city name is too long (max 50)")
	ErrDuplicateName  = errors.New("this city is already in the list")
	ErrActiveRequired = errors.New("is_active is required")
	ErrOrderMismatch  = errors.New("the ids must list every city exactly once; reload the list and try again")
)

func normalizeName(name string) (string, error) {
	name = textkey.Clean(name)
	switch {
	case name == "":
		return "", ErrNameRequired
	case utf8.RuneCountInString(name) > maxNameLen:
		return "", ErrNameTooLong
	}
	return name, nil
}

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, activeOnly bool) ([]*BaseCity, error) {
	return s.repo.List(ctx, activeOnly)
}

func (s *Service) Create(ctx context.Context, req *CreateRequest) (*BaseCity, error) {
	name, err := normalizeName(req.Name)
	if err != nil {
		return nil, err
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	return s.repo.Create(ctx, name, req.SortOrder, active)
}

func (s *Service) Update(ctx context.Context, id int, req *UpdateRequest) (*BaseCity, error) {
	name, err := normalizeName(req.Name)
	if err != nil {
		return nil, err
	}
	if req.IsActive == nil {
		return nil, ErrActiveRequired
	}
	return s.repo.Update(ctx, id, name, req.SortOrder, *req.IsActive)
}

func (s *Service) Delete(ctx context.Context, id int) error { return s.repo.Delete(ctx, id) }

// Reorder gives the cities sort_order 10, 20, ... in the order of ids.
func (s *Service) Reorder(ctx context.Context, ids []int) error {
	return s.repo.Reorder(ctx, ids)
}
