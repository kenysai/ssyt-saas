package recruit

import (
	"context"
	"errors"
	"fmt"

	"github.com/dgt-saas/backend/internal/modules/district"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// citySelection is a 城市 (a candidate's Base城市, a vacancy's Base城市) as it is stored: at most one of the two
// channels carries a value, the rule chk_candidates_district_exclusive / chk_job_vacancies_district_exclusive keeps.
type citySelection struct {
	code *string // districts.code, nil = no dictionary city
	text *string // base_city / base_location, nil = no hand-typed city
}

// cleanDistrictCode is the dictionary channel of a request: nil for "not given" (missing, null or blank), else the
// code as written, trimmed. Whether it names a live district is the caller's check.
func cleanDistrictCode(code *string) *string {
	if code == nil {
		return nil
	}
	c := textkey.Clean(*code)
	if c == "" {
		return nil
	}
	return &c
}

// selectCity resolves the 城市 of a write request from its two channels. mentioned reports whether the request names
// either of them at all: an update that names neither leaves the 城市 it has. The two channels are exclusive -- a
// code clears the text and the other way round, and a code and a text that both carry a value is
// RECRUIT_CITY_CONFLICT (there is no way to tell which one the sender meant). A blank channel is "none": a code
// given as "" clears both, which is what the "not filled in" choice of the form sends. When neither channel carries
// a value the selection is empty and the caller applies its own default text ("未知" for a candidate, "" for a
// vacancy) and its own length limit.
func selectCity(mentioned bool, districtCode, baseCity *string) (citySelection, bool, error) {
	if !mentioned {
		return citySelection{}, false, nil
	}
	code := cleanDistrictCode(districtCode)
	text := ""
	if baseCity != nil {
		text = textkey.Clean(*baseCity)
	}
	if code != nil && text != "" {
		return citySelection{}, false, ErrRecruitCityConflict
	}
	if code != nil {
		return citySelection{code: code}, true, nil
	}
	if text == "" {
		return citySelection{}, true, nil
	}
	return citySelection{text: &text}, true, nil
}

// checkDistrict refuses a code that is not a live row of the dictionary: RECRUIT_DISTRICT_UNKNOWN. A code is six
// digits, so anything else can never name a row and is refused here rather than by the column.
func (s *Service) checkDistrict(ctx context.Context, code string) error {
	if len(code) != district.CodeLen {
		return ErrRecruitDistrictUnknown
	}
	ok, err := district.Exists(ctx, s.repo.pool, code)
	if err != nil {
		return err
	}
	if !ok {
		return ErrRecruitDistrictUnknown
	}
	return nil
}

// matchDistrict resolves a hand-typed city to the dictionary: the city level first, then the province, the same
// precedence the backfills (000237/000238/000239) and the employee repository use ("吉林" is 220200, not the province
// 220000 above it). A text that names no district returns nil -- the field then keeps its text ("未知", an overseas
// city, an alias). It is for the import, which has no form to point at: a resume or a spreadsheet cell that reads a
// city this data does not carry is not a reason to fail the row.
func (r *Repository) matchDistrict(ctx context.Context, q Querier, name string) (*string, error) {
	name = textkey.Clean(name)
	if name == "" {
		return nil, nil
	}
	var code string
	err := q.QueryRow(ctx, `
		SELECT code FROM (
			SELECT code, 0 AS rank FROM districts WHERE level = 2 AND deleted_at IS NULL AND text_key(name) = text_key($1::text)
			UNION ALL
			SELECT code, 1 AS rank FROM districts WHERE level = 1 AND deleted_at IS NULL AND text_key(name) = text_key($1::text)
		) d ORDER BY rank LIMIT 1`, name).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("match district: %w", err)
	}
	return &code, nil
}

// constraintOf is the name of the constraint a write violated ("" for anything else): the checks in front of a
// write do not see a concurrent change, so the database's own refusal has to be named too.
func constraintOf(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// sameCity reports whether two selections name the same 城市: the same code, or the same text (nil = none).
func sameCity(a, b citySelection) bool {
	return sameStringPtr(a.code, b.code) && sameStringPtr(a.text, b.text)
}

func sameStringPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// candidateCity is the 城市 a locked candidate row holds, as the two channels.
func candidateCity(row *candidateRow) citySelection {
	sel := citySelection{code: row.DistrictCode}
	if row.BaseCity != "" {
		t := row.BaseCity
		sel.text = &t
	}
	return sel
}

// cityName is the 城市 of a candidate or a vacancy as a reader sees it, for the change trail: the display name of the
// dictionary city ("浙江 / 杭州"), the hand-typed text, or "" when there is none.
func (s *Service) cityName(ctx context.Context, sel citySelection) (string, error) {
	if sel.code == nil {
		if sel.text == nil {
			return "", nil
		}
		return *sel.text, nil
	}
	names, err := district.DisplayNames(ctx, s.repo.pool, []string{*sel.code})
	if err != nil {
		return "", err
	}
	return names[*sel.code], nil
}

// candidateDistrictError maps a write the database refused on one of the candidate city constraints to the answer
// the API gives: the code names no dictionary row, or the row carries a code and a text at once. nil for anything
// else (the checks in front of the write do not see a concurrent change).
func candidateDistrictError(err error) error {
	switch constraintOf(err) {
	case "candidates_district_code_fkey":
		return ErrRecruitDistrictUnknown
	case "chk_candidates_district_exclusive":
		return ErrRecruitCityConflict
	}
	return nil
}

// jobDistrictError is candidateDistrictError for a vacancy.
func jobDistrictError(err error) error {
	switch constraintOf(err) {
	case "job_vacancies_district_code_fkey":
		return ErrRecruitDistrictUnknown
	case "chk_job_vacancies_district_exclusive":
		return ErrRecruitCityConflict
	}
	return nil
}
