// Package sorting turns a list request's sort field and order into an ORDER BY clause.
//
// A list may only be sorted by the fields its repository names in a whitelist: the request's field is looked up
// there, never put into the SQL. An empty field keeps the list's own default order. Every explicit order ends with
// a tie-breaker (usually the primary key), so pages do not repeat or skip rows when two rows share the sort value.
package sorting

import (
	"strings"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

const (
	Asc  = "asc"
	Desc = "desc"
)

// OrderBy returns the ORDER BY clause for field/order. allowed maps a field name to its SQL expression.
// def is returned unchanged when field is empty. tiebreaker is appended to an explicit order so the order is
// stable across pages; it is not added to def (the default order spells its own tie-breaker).
// An unknown field or direction is a 400 naming the query parameter, like the other list filters.
func OrderBy(field, order string, allowed map[string]string, def, tiebreaker string) (string, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		if strings.TrimSpace(order) != "" {
			return "", apperrors.Param("order")
		}
		return def, nil
	}

	expr, ok := allowed[field]
	if !ok {
		return "", apperrors.Param("sort")
	}

	dir := strings.ToLower(strings.TrimSpace(order))
	if dir == "" {
		dir = Asc
	}
	if dir != Asc && dir != Desc {
		return "", apperrors.Param("order")
	}
	direction := strings.ToUpper(dir)

	clause := expr + " " + direction + " NULLS LAST"
	if tiebreaker != "" {
		clause += ", " + tiebreaker + " " + direction + " NULLS LAST"
	}
	return clause, nil
}
