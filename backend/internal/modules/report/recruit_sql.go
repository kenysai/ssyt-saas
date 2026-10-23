package report

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/recruit"
)

// rqArgs collects the arguments of one query and hands out their placeholders: user input never gets into the SQL
// text, only "$n".
type rqArgs struct{ vals []any }

func (a *rqArgs) add(v any) string {
	a.vals = append(a.vals, v)
	return fmt.Sprintf("$%d", len(a.vals))
}

// The two kinds of figure (see recruit/scope.go). A stock figure says how many people stand where right now, so it
// leaves out the people moved to the talent pool; an event figure says what happened in a period (resumes entered,
// interviews held, offers sent, people hired), so it must not: moving a person to the pool must not rewrite the
// report of last week. Every query of the recruitment reports says which it is in a "stock" or "event" comment,
// and takes its candidate conditions from candScope, the only place that spells them.
type scopeKind int

const (
	scopeStock scopeKind = iota
	scopeEvent
)

// candScope is the condition every query on candidates (alias "c") carries: not in the recycle bin, in the
// pipeline when the figure is a stock, and within the request's recruitment scope (which fails closed: a context
// without a scope sees nothing). What hangs off a candidate (interviews, offers, timeline events) is joined to
// the candidate first and limited through it, never by its own author column.
func candScope(ctx context.Context, a *rqArgs, kind scopeKind) string {
	conds := []string{recruit.NotDeleted("c")}
	if kind == scopeStock {
		conds = append(conds, recruit.PipelineOnly("c"))
	}
	if own := recruit.OwnerCond(ctx, "c", a.add); own != "" {
		conds = append(conds, own)
	}
	return strings.Join(conds, " AND ")
}

// rangeConds are the conditions keeping col inside the half-open instants [from, to); a nil side is open.
func rangeConds(col string, from, to *time.Time, a *rqArgs) []string {
	var conds []string
	if from != nil {
		conds = append(conds, col+" >= "+a.add(*from))
	}
	if to != nil {
		conds = append(conds, col+" < "+a.add(*to))
	}
	return conds
}

// and joins conditions with AND.
func and(conds ...string) string { return strings.Join(conds, " AND ") }

// The status words, in the order the reports list them.
var statusWords = func() []string {
	out := make([]string, len(recruit.AllStatuses))
	for i, s := range recruit.AllStatuses {
		out[i] = string(s)
	}
	return out
}()

// inHand are the statuses of a candidate who is still being worked on: from 待审 to 待入职.
const inHand = `('待审', '待约面', '面试中', '待录用', '待入职')`

// bjDay is the Beijing calendar day of a timestamptz expression; only used in a select list or a group by, never
// in a condition that could use an index.
func bjDay(expr string) string { return "(" + expr + " AT TIME ZONE 'Asia/Shanghai')::date" }

// pipelineOnly is the stock condition on candidate "c", for a FILTER clause inside an aggregate (a stock column
// next to an event column of the same query).
var pipelineOnly = recruit.PipelineOnly("c")
