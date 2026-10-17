package employee

import (
	"errors"
	"sort"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/textkey"
)

var (
	ErrWorkplaceNotFound        = errors.New("workplace not found")
	ErrWorkplaceInactive        = errors.New("workplace is inactive")
	ErrWorkplaceCompanyMismatch = errors.New("workplace does not belong to the employee's company")
	ErrBaseCityTooLong          = errors.New("base city is too long (max 50 characters)")
)

const maxBaseCityLen = 50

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
// (nil = not found), companyID the employee's company after the change. The workplace must belong to that
// company; it must also be active, but only when the employee is newly given it (an inactive workplace
// someone already works at stays valid, it just cannot be picked again).
func checkWorkplace(ref *workplaceRef, companyID *int, newlyChosen bool) error {
	switch {
	case ref == nil:
		return ErrWorkplaceNotFound
	case companyID == nil || ref.CompanyID != *companyID:
		return ErrWorkplaceCompanyMismatch
	case newlyChosen && !ref.IsActive:
		return ErrWorkplaceInactive
	}
	return nil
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
