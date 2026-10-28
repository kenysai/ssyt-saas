package invoice

import (
	"context"
	"strings"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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
	p := &SavedParty{Name: tidy(req.Name), Address: tidy(req.Address), Note: tidy(req.Note), ClientID: req.ClientID}
	if p.Name == "" {
		return nil, ErrPartyNameRequired
	}
	for _, l := range []lengthLimit{{"name", p.Name, 255}, {"address", p.Address, maxLongText}, {"note", p.Note, 255}} {
		if err := checkLen(l.field, l.v, l.max); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// checkPartyClient refuses a client that does not exist, so the entry never points at nothing.
func (s *Service) checkPartyClient(ctx context.Context, clientID *int) error {
	if clientID == nil {
		return nil
	}
	if *clientID <= 0 {
		return apperrors.ClientNotFound
	}
	ok, err := s.repo.ClientExists(ctx, *clientID)
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.ClientNotFound
	}
	return nil
}

func (s *Service) CreateParty(ctx context.Context, req *SavedPartyRequest, by string) (*SavedParty, error) {
	p, err := normalizeParty(req)
	if err != nil {
		return nil, err
	}
	if err := s.checkPartyClient(ctx, p.ClientID); err != nil {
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
	if err := s.checkPartyClient(ctx, p.ClientID); err != nil {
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
