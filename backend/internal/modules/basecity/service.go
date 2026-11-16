package basecity

import (
	"context"
	"net/http"

	"github.com/dgt-saas/backend/internal/modules/district"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

var (
	ErrNotFound = apperrors.Def(http.StatusNotFound, "BASE_CITY_NOT_FOUND", "Base地不存在")
	// A row is a city of the dictionary: the request names one, and the name comes from the dictionary.
	ErrDistrictRequired = apperrors.Def(http.StatusBadRequest, "BASE_CITY_DISTRICT_REQUIRED", "请选择一个城市")
	ErrDistrictUnknown  = apperrors.Def(http.StatusBadRequest, "BASE_CITY_DISTRICT_UNKNOWN", "所选城市不存在")
	// One row per city: a second one would offer the same city twice.
	ErrDistrictTaken  = apperrors.Def(http.StatusBadRequest, "BASE_CITY_DISTRICT_TAKEN", "这个城市已经在常用列表里")
	ErrActiveRequired = apperrors.Required("is_active")
	ErrOrderMismatch  = apperrors.Def(http.StatusBadRequest, "BASE_CITY_ORDER_MISMATCH", "排序列表与当前城市不一致，请刷新后重试")
)

// cleanDistrictCode is the dictionary channel of a request: the code as written, trimmed. Whether it names a live
// district is the dictionary's answer (Repository.districtName).
func cleanDistrictCode(code string) (string, error) {
	code = textkey.Clean(code)
	if code == "" {
		return "", ErrDistrictRequired
	}
	// A code is six digits: anything else can never name a row and is refused before the database is asked.
	if len(code) != district.CodeLen {
		return "", ErrDistrictUnknown
	}
	return code, nil
}

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, activeOnly bool) ([]*BaseCity, error) {
	return s.repo.List(ctx, activeOnly)
}

// Create adds a city of the dictionary to the list. Its name is the dictionary's: what a row keeps is its place in
// the list and whether it is on, not a wording of its own.
func (s *Service) Create(ctx context.Context, req *CreateRequest) (*BaseCity, error) {
	code, err := cleanDistrictCode(req.DistrictCode)
	if err != nil {
		return nil, err
	}
	name, err := s.repo.districtName(ctx, code)
	if err != nil {
		return nil, err
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	return s.repo.Create(ctx, code, name, req.SortOrder, active)
}

// Update changes the place of a row and whether it is offered. A city cannot be renamed: that is the dictionary's.
func (s *Service) Update(ctx context.Context, id int, req *UpdateRequest) (*BaseCity, error) {
	if req.IsActive == nil {
		return nil, ErrActiveRequired
	}
	return s.repo.Update(ctx, id, req.SortOrder, *req.IsActive)
}

func (s *Service) Delete(ctx context.Context, id int) error { return s.repo.Delete(ctx, id) }

// Reorder gives the cities sort_order 10, 20, ... in the order of ids.
func (s *Service) Reorder(ctx context.Context, ids []int) error {
	return s.repo.Reorder(ctx, ids)
}
