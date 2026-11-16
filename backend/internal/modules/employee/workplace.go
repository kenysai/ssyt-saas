package employee

import (
	"context"
	"sort"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

// normalizeBaseCity cleans the text (textkey.Clean: trimmed, whitespace runs one space); nil means "no base
// city" (blank input). More than 50 characters is
// an error (the column is VARCHAR(50), counted in characters, not bytes).
func normalizeBaseCity(s string) (*string, error) {
	s = textkey.Clean(s)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > maxBaseCityLen {
		return nil, ErrBaseCityTooLong
	}
	return &s, nil
}

// resolveWorkplace applies an update request's workplace_id to the current one: nil = unchanged,
// 0 = cleared, anything else = that workplace.
func resolveWorkplace(current, requested *int) *int {
	switch {
	case requested == nil:
		return current
	case *requested == 0:
		return nil
	default:
		id := *requested
		return &id
	}
}

func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// checkWorkplace validates the workplace an employee ends up with. ref is the non-deleted workplace row
// (nil = not found). Any workplace may be chosen, whatever its company or client: it must only be active, and only
// when it is newly given (an inactive workplace someone already works at stays valid, it just cannot be picked
// again).
func checkWorkplace(ref *workplaceRef, newlyChosen bool) error {
	switch {
	case ref == nil:
		return ErrWorkplaceNotFound
	case newlyChosen && !ref.IsActive:
		return ErrWorkplaceInactive
	}
	return nil
}

// citySelection is a Base地 as it is stored: at most one of the two channels carries a value.
type citySelection struct {
	code *string // districts.code, nil = no dictionary city
	text *string // base_city, nil = no hand-typed city
}

// display is the Base地 as a reader sees it before the dictionary name is loaded: the text of the "other"
// channel, else "" (a code has no wording of its own until the name is read).
func (s citySelection) display() string {
	if s.text == nil {
		return ""
	}
	return *s.text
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

func textOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// sameString compares two optional texts by value (nil = none).
func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// selectCity resolves the Base地 of a write request from its two channels. changed reports whether the request
// mentions either of them at all: an update that mentions neither leaves the Base地 it has. The two channels are
// exclusive -- a code clears the text and the other way round, and a code and a text that both carry a value is
// EMPLOYEE_CITY_CONFLICT (there is no way to tell which one the sender meant). A blank channel is "none": a code
// given as "" with no text clears both, which is what the "not filled in" choice of the form sends.
func selectCity(districtCode, baseCity *string) (citySelection, bool, error) {
	if districtCode == nil && baseCity == nil {
		return citySelection{}, false, nil
	}
	code := cleanDistrictCode(districtCode)
	text, err := normalizeBaseCity(textOrEmpty(baseCity))
	if err != nil {
		return citySelection{}, false, err
	}
	if code != nil && text != nil {
		return citySelection{}, false, ErrEmployeeCityConflict
	}
	if code != nil {
		return citySelection{code: code}, true, nil
	}
	// Only the text channel was mentioned (or it was given blank): the code channel is cleared either way.
	return citySelection{text: text}, true, nil
}

// checkDistrict refuses a code that is not a live row of the dictionary: EMPLOYEE_DISTRICT_UNKNOWN. A code is six
// digits, so anything else can never name a row and is refused here rather than by the column.
func (s *Service) checkDistrict(ctx context.Context, code string) error {
	if len(code) != districtCodeLen {
		return ErrEmployeeDistrictUnknown
	}
	ok, err := s.repo.districtExists(ctx, code)
	if err != nil {
		return err
	}
	if !ok {
		return ErrEmployeeDistrictUnknown
	}
	return nil
}

// districtCodeLen is the length of a GB/T 2260 code (the column is VARCHAR(6)).
const districtCodeLen = 6

// cityName is the Base地 of a person as a reader sees it, for the audit trail: the display name of the dictionary
// city ("浙江 / 杭州"), the hand-typed text, or "" when there is none.
func (s *Service) cityName(ctx context.Context, sel citySelection) (string, error) {
	if sel.code == nil {
		return sel.display(), nil
	}
	names, err := s.repo.districtDisplayNames(ctx, []string{*sel.code})
	if err != nil {
		return "", err
	}
	return names[*sel.code], nil
}

// mergeBaseCitySuggestions builds the options of the Base地 field. listed are the maintained active cities
// in list order (always offered, even with no employee); used are the distinct texts employees have, with
// counts. Texts that are the same city (case/space-insensitive) are counted together; used texts that match
// no listed city follow, most used first, shown as the form their employees use most.
func mergeBaseCitySuggestions(listed []string, used []BaseCitySuggestion) []BaseCitySuggestion {
	type group struct {
		total    int
		best     string
		bestSeen int
	}
	groups := map[string]*group{}
	for _, u := range used {
		k := textkey.Key(u.Value)
		g := groups[k]
		if g == nil {
			g = &group{}
			groups[k] = g
		}
		g.total += u.Count
		if u.Count > g.bestSeen || (u.Count == g.bestSeen && u.Value < g.best) {
			g.best, g.bestSeen = u.Value, u.Count
		}
	}

	out := make([]BaseCitySuggestion, 0, len(listed)+len(groups))
	for _, name := range listed {
		k := textkey.Key(name)
		if g, ok := groups[k]; ok {
			out = append(out, BaseCitySuggestion{Value: name, Count: g.total, Listed: true})
			delete(groups, k)
		} else {
			out = append(out, BaseCitySuggestion{Value: name, Listed: true})
		}
	}
	others := make([]BaseCitySuggestion, 0, len(groups))
	for _, g := range groups {
		others = append(others, BaseCitySuggestion{Value: g.best, Count: g.total})
	}
	sort.Slice(others, func(i, j int) bool {
		if others[i].Count != others[j].Count {
			return others[i].Count > others[j].Count
		}
		return others[i].Value < others[j].Value
	})
	return append(out, others...)
}
