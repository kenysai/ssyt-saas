package recruit

import (
	"context"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

// OwnerCond is ownerCond for code outside this package (the recruitment reports): the SQL condition limiting
// alias.created_by_user_id to what the request's recruitment scope allows. bind appends a query argument and
// returns its placeholder ("$3"). It returns "" when the request sees everything and "FALSE" when ctx carries no
// scope (fails closed, like every other use of the scope).
func OwnerCond(ctx context.Context, alias string, bind func(any) string) string {
	return datascope.OwnerCondition(ctx, alias+".created_by_user_id", bind)
}
