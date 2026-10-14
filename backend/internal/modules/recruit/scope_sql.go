package recruit

import (
	"context"
	"fmt"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

// sqlArgs collects the arguments of one query and hands out their placeholders: user input never gets into
// the SQL text, only "$n".
type sqlArgs struct{ vals []any }

// Add appends v and returns its placeholder.
func (a *sqlArgs) Add(v any) string {
	a.vals = append(a.vals, v)
	return fmt.Sprintf("$%d", len(a.vals))
}

// ownerCond limits alias.created_by_user_id to what the request's recruitment scope allows. It returns ""
// when the request sees everything; a context with no scope sees nothing ("FALSE", never "no limit").
// Every query that reads or writes candidates, or what hangs off them, must apply it.
func ownerCond(ctx context.Context, alias string, a *sqlArgs) string {
	return datascope.OwnerCondition(ctx, alias+".created_by_user_id", a.Add)
}

// where joins non-empty conditions with AND, as " WHERE ..." (or "" when there are none).
func where(conds ...string) string {
	kept := make([]string, 0, len(conds))
	for _, c := range conds {
		if c != "" {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(kept, " AND ")
}

// likePattern turns user input into a case-insensitive "contains" pattern for ILIKE, escaping the LIKE
// wildcards so a "%" or "_" typed by the user matches itself.
func likePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}
