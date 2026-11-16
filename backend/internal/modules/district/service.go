package district

import "context"

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// List returns the dictionary the Base地 picker is built from.
func (s *Service) List(ctx context.Context) ([]*District, error) {
	return s.repo.List(ctx)
}
