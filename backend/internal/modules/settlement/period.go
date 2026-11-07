package settlement

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"math"
	"sort"
	"time"
)

// Reach is what a reader may see. The finance director and the administrators read every pair; a BU leader reads the
// pairs their own BU is one side of, and nothing of another pair's money.
type Reach struct {
	All bool
	BUs []int
}

// allows reports whether a pair is within the reach. A negative side is an id nobody resolved to a BU, and belongs to
// nobody's reach but the reader who sees everything.
func (r Reach) allows(supply, demand int) bool {
	if r.All {
		return true
	}
	for _, bu := range r.BUs {
		if bu == supply || bu == demand {
			return true
		}
	}
	return false
}

// BUsOf is the reach of the person behind the account: the BUs they answer for.
func (s *Service) BUsOf(ctx context.Context, employeeID int) ([]int, error) {
	return s.repo.busOf(ctx, employeeID)
}

// Month returns one month of internal settlement. A closed month is read back from the lines its close wrote; a draft
// is computed now, so a corrected assignment or a new price shows up as soon as it is entered.
func (s *Service) Month(ctx context.Context, month time.Time, reach Reach) (*MonthView, error) {
	periods, err := s.repo.periods(ctx, s.repo.pool)
	if err != nil {
		return nil, err
	}
	view := &MonthView{
		Month:         month.Format("2006-01"),
		Status:        StatusDraft,
		Lines:         make([]Line, 0),
		Anomalies:     make([]Anomaly, 0),
		ClosedThrough: latestLabel(periods),
	}

	if period := periodOn(periods, month); period != nil {
		lines, err := s.repo.lines(ctx, s.repo.pool, month)
		if err != nil {
			return nil, err
		}
		view.Status = StatusClosed
		view.ClosedBy = period.ClosedBy
		view.ClosedByName = period.ClosedByName
		closedAt := period.ClosedAt
		view.ClosedAt = &closedAt
		for _, line := range lines {
			if reach.allows(line.SupplyBU.ID, line.DemandBU.ID) {
				view.Lines = append(view.Lines, line)
				view.Total = round(view.Total+line.Amount, 2)
			}
		}
		return view, nil
	}

	p, err := s.priceMonth(ctx, month)
	if err != nil {
		return nil, err
	}
	lines, unpriced := p.lines()
	for _, line := range lines {
		if reach.allows(line.SupplyBU.ID, line.DemandBU.ID) {
			view.Lines = append(view.Lines, line)
			view.Total = round(view.Total+line.Amount, 2)
		}
	}
	anomalies := append(p.anomalies, unpriced...)
	for _, a := range anomalies {
		if reach.allows(a.SupplyBUID, 0) {
			view.Anomalies = append(view.Anomalies, a)
		}
	}

	if month.Before(LaunchMonth) {
		view.BlockedReason = BlockedLaunch
	} else if _, inOrder := nextCloseable(periods, month); !inOrder {
		view.BlockedReason = BlockedOrder
	} else if len(anomalies) > 0 {
		view.BlockedReason = BlockedAnomalies
	} else {
		view.CanClose = true
	}
	return view, nil
}

// Close closes a month: it writes the month's own lines, then the difference every already closed month shows against
// what it would charge today, then the month itself - all in one transaction. A close cannot be undone; a mistake is
// corrected by the next close, which writes an adjustment naming the month it adjusts.
func (s *Service) Close(ctx context.Context, month time.Time, closedBy string) (*MonthView, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		view, err := s.closeSnapshot(ctx, month, closedBy)
		if err == nil {
			return view, nil
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "40001" && pgErr.Code != "23505") {
			return nil, err
		}
		last = err
		periods, readErr := s.repo.periods(ctx, s.repo.pool)
		if readErr != nil {
			return nil, readErr
		}
		if periodOn(periods, month) != nil {
			return nil, ErrAlreadyClosed.With("month", month.Format("2006-01"))
		}
		if pgErr.Code == "23505" {
			return nil, err
		}
	}
	return nil, last
}

func (s *Service) closeSnapshot(ctx context.Context, month time.Time, closedBy string) (*MonthView, error) {
	originalRepo, originalAllocation := s.repo, s.allocation
	label := month.Format("2006-01")

	// Before the feature went live nothing was priced, and a close there would write a debt that never existed.
	if month.Before(LaunchMonth) {
		return nil, ErrBeforeLaunch.With("month", label).With("first", LaunchMonth.Format("2006-01"))
	}

	tx, err := s.repo.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	snapshot := *s
	snapshot.repo = &Repository{pool: &snapshotDB{Tx: tx}}
	snapshot.allocation = s.allocation.WithTransaction(tx)
	s = &snapshot
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, "settlement_periods:"+label); err != nil {
		return nil, err
	}
	p, err := s.priceMonth(ctx, month)
	if err != nil {
		return nil, err
	}
	lines, unpriced := p.lines()
	anomalies := append(p.anomalies, unpriced...)
	periods, err := s.repo.periods(ctx, tx)
	if err != nil {
		return nil, err
	}
	if periodOn(periods, month) != nil {
		return nil, ErrAlreadyClosed.With("month", label)
	}
	if next, inOrder := nextCloseable(periods, month); !inOrder {
		return nil, ErrOutOfOrder.With("month", next.Format("2006-01"))
	}
	if len(anomalies) > 0 {
		return nil, ErrCannotClose.With("month", label).With("count", len(anomalies))
	}

	rows := make([]lineRow, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, lineRow{
			month:      month,
			kind:       KindRegular,
			employeeID: line.EmployeeID,
			projectID:  line.ProjectID,
			supplyBU:   line.SupplyBU.ID,
			demandBU:   line.DemandBU.ID,
			level:      line.BaseLevel,
			manmonths:  line.ManMonths,
			rate:       line.Rate,
			amount:     line.Amount,
		})
	}

	// nextCloseable guarantees every period is earlier than this month, in order.
	for _, earlier := range periods {
		adjustments, blocked, err := s.adjustments(ctx, tx, earlier.Month, month)
		if err != nil {
			return nil, err
		}
		if len(blocked) > 0 {
			return nil, ErrCannotClose.With("month", blocked[0].Month).With("count", len(blocked))
		}
		rows = append(rows, adjustments...)
	}

	if err := s.repo.insertLines(ctx, tx, rows); err != nil {
		return nil, err
	}
	if err := s.repo.insertPeriod(ctx, tx, month, closedBy); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO settlement_context(month,projects,departments) SELECT $1,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name,'bu_id',bu_id)) FROM projects),'[]'::jsonb),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name,'parent_id',parent_id,'kind',kind)) FROM departments),'[]'::jsonb)`, month); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return (&Service{repo: originalRepo, allocation: originalAllocation}).Month(ctx, month, Reach{All: true})
}

// adjustments compares one already closed month with what it would charge today, and returns the difference as lines
// of the closing month. A pair the closed month already holds keeps the level and the rate it was closed with - a
// raise today must not rewrite a month already settled. A pair it does not hold is priced at the person's level today
// and the rate of that month, since that is the price it would have had.
func (s *Service) adjustments(ctx context.Context, q querier, earlier, month time.Time) ([]lineRow, []Anomaly, error) {
	was, err := s.repo.recordedLines(ctx, q, earlier)
	if err != nil {
		return nil, nil, err
	}
	// Older closes predate context snapshots. Do not invent their organization history.
	// Finance can explicitly supply it through a recorded context correction.
	var hasContext bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM settlement_context WHERE month=$1)`, earlier).Scan(&hasContext); err != nil {
		return nil, nil, err
	}
	if !hasContext {
		return nil, nil, nil
	}
	now, err := s.priceMonth(ctx, earlier)
	if err != nil {
		return nil, nil, err
	}
	charges := now.byKey()
	blocked := now.anomalies

	keys := make([]lineKey, 0, len(was)+len(charges))
	seen := make(map[lineKey]bool, len(was)+len(charges))
	for k := range was {
		seen[k] = true
		keys = append(keys, k)
	}
	for k := range charges {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.employeeID != b.employeeID {
			return a.employeeID < b.employeeID
		}
		if a.projectID != b.projectID {
			return a.projectID < b.projectID
		}
		if a.supplyBU != b.supplyBU {
			return a.supplyBU < b.supplyBU
		}
		return a.demandBU < b.demandBU
	})

	adjusted := earlier.Format("2006-01")
	rows := make([]lineRow, 0, len(keys))
	for _, key := range keys {
		wasManMonths := was[key].manmonths
		nowManMonths := charges[key].manmonths // zero when the pair is gone
		delta := round(nowManMonths-wasManMonths, 3)
		if math.Abs(delta) < 0.0005 {
			continue
		}

		current := charges[key]
		frozen := was[key]
		level, rate := frozen.level, frozen.rate
		if level == "" {
			// The pair is new for the closed month: it was created after that month was closed, so it has no price
			// of its own and takes the one the month's rate card gives its level.
			level = current.level
			rate = now.rates[level]
			if rate == 0 {
				blocked = append(blocked, reason(Anomaly{
					Month:          adjusted,
					EmployeeID:     current.employeeID,
					EmployeeName:   current.employeeName,
					EmployeeNo:     current.employeeNo,
					ProjectID:      current.projectID,
					ProjectName:    current.projectName,
					DepartmentID:   current.departmentID,
					DepartmentName: current.departmentName,
					SupplyBUID:     current.supply.ID,
					ManMonths:      current.manmonths,
				}, ReasonNoRate))
				continue
			}
		}

		rows = append(rows, lineRow{
			month:      month,
			kind:       KindAdjustment,
			adjusts:    &earlier,
			employeeID: key.employeeID,
			projectID:  key.projectID,
			supplyBU:   key.supplyBU,
			demandBU:   key.demandBU,
			level:      level,
			manmonths:  delta,
			rate:       rate,
			amount:     round(delta*rate, 2),
		})
	}
	return rows, blocked, nil
}

// periodOn is the closed period of the month, or nil while it is still a draft.
func periodOn(periods []Period, month time.Time) *Period {
	for i := range periods {
		if periods[i].Month.Equal(month) {
			return &periods[i]
		}
	}
	return nil
}

// latestLabel is the latest closed month as YYYY-MM, "" when nothing is closed yet.
func latestLabel(periods []Period) string {
	if len(periods) == 0 {
		return ""
	}
	return periods[len(periods)-1].Month.Format("2006-01")
}

// nextCloseable is the month a close would have to be, and whether target is that month. Closing follows the
// calendar: the first close may be any month, and every later one is the month after the latest closed one, so no
// month is skipped and none is closed twice.
func nextCloseable(periods []Period, target time.Time) (time.Time, bool) {
	if len(periods) == 0 {
		return target, true
	}
	next := periods[len(periods)-1].Month.AddDate(0, 1, 0)
	return next, next.Equal(target)
}

type snapshotDB struct{ pgx.Tx }

func (s *snapshotDB) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return s.Begin(ctx)
}
