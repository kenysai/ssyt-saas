package invoice

import (
	"context"
	"strings"
)

// maxPartyOptions bounds one list: a company has hundreds of customers, not tens of thousands.
const maxPartyOptions = 1000

func (s *Service) ListParties(ctx context.Context, keyword string, limit int) ([]*SavedParty, error) {
	if limit <= 0 || limit > maxPartyOptions {
		limit = maxPartyOptions
	}
	return s.repo.ListParties(ctx, strings.TrimSpace(keyword), limit)
}

func normalizeParty(req *SavedPartyRequest) (*SavedParty, error) {
	p := &SavedParty{Name: tidy(req.Name), Address: tidy(req.Address), Note: tidy(req.Note)}
	if p.Name == "" {
		return nil, invalid("name is required")
	}
	for field, v := range map[string]struct {
		v   string
		max int
	}{"name": {p.Name, 255}, "address": {p.Address, maxLongText}, "note": {p.Note, 255}} {
		if err := checkLen(field, v.v, v.max); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (s *Service) CreateParty(ctx context.Context, req *SavedPartyRequest, by string) (*SavedParty, error) {
	p, err := normalizeParty(req)
	if err != nil {
		return nil, err
	}
	p.CreatedBy = by
	if err := s.repo.CreateParty(ctx, p); err != nil {
		return nil, err
	}
	return s.repo.GetParty(ctx, p.ID)
}

func (s *Service) UpdateParty(ctx context.Context, id int, req *SavedPartyRequest) (*SavedParty, error) {
	p, err := normalizeParty(req)
	if err != nil {
		return nil, err
	}
	p.ID = id
	if err := s.repo.UpdateParty(ctx, p); err != nil {
		return nil, err
	}
	return s.repo.GetParty(ctx, id)
}

func (s *Service) DeleteParty(ctx context.Context, id int) error {
	return s.repo.DeleteParty(ctx, id)
}
