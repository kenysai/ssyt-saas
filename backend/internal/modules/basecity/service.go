package basecity

import (
	"context"
	"net/http"
	"unicode/utf8"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

var (
	ErrNotFound       = apperrors.Def(http.StatusNotFound, "BASE_CITY_NOT_FOUND", "Base地不存在")
	ErrNameRequired   = apperrors.Def(http.StatusBadRequest, "BASE_CITY_NAME_REQUIRED", "城市名称不能为空")
	ErrNameTooLong    = apperrors.Def(http.StatusBadRequest, "BASE_CITY_NAME_TOO_LONG", "城市名称不能超过 50 个字符").With("max", maxNameLen)
	ErrDuplicateName  = apperrors.Def(http.StatusConflict, "BASE_CITY_NAME_TAKEN", "该城市已在列表中")
	ErrActiveRequired = apperrors.Required("is_active")
	ErrOrderMismatch  = apperrors.Def(http.StatusBadRequest, "BASE_CITY_ORDER_MISMATCH", "排序列表与当前城市不一致，请刷新后重试")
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
