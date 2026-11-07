package settlement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/orgscope"
)

type settlementDB interface {
	querier
	Begin(context.Context) (pgx.Tx, error)
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}
type Repository struct{ pool settlementDB }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// created_by holds the user id; the name is joined in because the screen shows who set the price.
const selectRateCard = `
	SELECT c.id, c.base_level, c.monthly_rate, to_char(c.valid_from, 'YYYY-MM-DD'), c.created_by,
		COALESCE(u.name, ''), c.created_at
	FROM internal_rate_cards c
	LEFT JOIN users u ON u.id = c.created_by`

func scanRateCard(row pgx.Row) (*RateCard, error) {
	c := &RateCard{}
	if err := row.Scan(&c.ID, &c.BaseLevel, &c.MonthlyRate, &c.ValidFrom, &c.CreatedBy, &c.CreatedByName, &c.CreatedAt); err != nil {
		return nil, err
	}
	return c, nil
}

// List returns every price, newest first within each level, so a screen can show a level's history without sorting.
func (r *Repository) List(ctx context.Context) ([]*RateCard, error) {
	rows, err := r.pool.Query(ctx, selectRateCard+` ORDER BY c.base_level, c.valid_from DESC, c.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("failed to list the rate cards: %w", err)
	}
	defer rows.Close()
	cards := make([]*RateCard, 0)
	for rows.Next() {
		c, err := scanRateCard(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan a rate card: %w", err)
		}
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

// Create appends a price. The rule is "later than everything the level already has": two writers entering rates for
// the same level at once would both pass that test against the same rows, so the transaction locks the level first.
func (r *Repository) Create(ctx context.Context, level string, rate float64, validFrom time.Time, createdBy string) (*RateCard, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, "internal_rate_cards:"+level); err != nil {
		return nil, fmt.Errorf("failed to lock the rate level: %w", err)
	}

	var latest *time.Time
	if err := tx.QueryRow(ctx,
		`SELECT MAX(valid_from) FROM internal_rate_cards WHERE base_level = $1`, level).Scan(&latest); err != nil {
		return nil, fmt.Errorf("failed to read the latest rate date: %w", err)
	}
	if latest != nil {
		switch {
		case validFrom.Equal(*latest):
			return nil, ErrExists
		case validFrom.Before(*latest):
			return nil, ErrBackdated.With("latest", latest.Format("2006-01-02"))
		}
	}

	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO internal_rate_cards (base_level, monthly_rate, valid_from, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id`, level, rate, validFrom, createdBy).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrExists
		}
		return nil, fmt.Errorf("failed to create the rate card: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return scanRateCard(r.pool.QueryRow(ctx, selectRateCard+` WHERE c.id = $1`, id))
}

// querier is what the pool and a transaction both answer, so the closing transaction reads and writes through one
// connection: what it compares against is what it is about to write.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Period is a closed month.
type Period struct {
	Month        time.Time
	Status       string
	ClosedBy     string
	ClosedByName string
	ClosedAt     time.Time
}

// periods reads every closed month, oldest first: a close needs the latest one to know which month is next, and the
// earlier ones to recompute them.
func (r *Repository) periods(ctx context.Context, q querier) ([]Period, error) {
	rows, err := q.Query(ctx, `
		SELECT p.month, p.status, p.closed_by, COALESCE(u.name, ''), p.closed_at
		FROM settlement_periods p
		LEFT JOIN users u ON u.id = p.closed_by
		ORDER BY p.month`)
	if err != nil {
		return nil, fmt.Errorf("failed to read the settlement periods: %w", err)
	}
	defer rows.Close()

	periods := make([]Period, 0)
	for rows.Next() {
		p := Period{}
		if err := rows.Scan(&p.Month, &p.Status, &p.ClosedBy, &p.ClosedByName, &p.ClosedAt); err != nil {
			return nil, fmt.Errorf("failed to scan a settlement period: %w", err)
		}
		periods = append(periods, p)
	}
	return periods, rows.Err()
}

// closedThrough is the latest closed month as YYYY-MM, empty when nothing has been closed.
func (r *Repository) closedThrough(ctx context.Context) (string, error) {
	var label string
	if err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(to_char(MAX(month), 'YYYY-MM'), '')
		FROM settlement_periods WHERE status = $1`, StatusClosed).Scan(&label); err != nil {
		return "", fmt.Errorf("failed to read the closed months: %w", err)
	}
	return label, nil
}

// insertPeriod writes the month's period row. The primary key is the month, so a second closer cannot add a second
// row even if it got past the check.
func (r *Repository) insertPeriod(ctx context.Context, q querier, month time.Time, closedBy string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO settlement_periods (month, status, closed_by) VALUES ($1, $2, $3)`,
		month, StatusClosed, closedBy)
	if err != nil {
		return fmt.Errorf("failed to close the settlement month: %w", err)
	}
	return nil
}

// lineRow is a line as it is written: ids only. Names are joined when the month is read back.
type lineRow struct {
	month      time.Time
	kind       string
	adjusts    *time.Time
	employeeID int
	projectID  int
	supplyBU   int
	demandBU   int
	level      string
	manmonths  float64
	rate       float64
	amount     float64
}

// insertLines writes the month's lines in one statement. A unique key over the pair protects a closing run that is
// repeated from writing the same difference twice.
func (r *Repository) insertLines(ctx context.Context, q querier, rows []lineRow) error {
	if len(rows) == 0 {
		return nil
	}
	kind := make([]string, len(rows))
	adjusts := make([]*string, len(rows))
	employeeID := make([]int, len(rows))
	projectID := make([]int, len(rows))
	supplyBU := make([]int, len(rows))
	demandBU := make([]int, len(rows))
	level := make([]string, len(rows))
	manmonths := make([]float64, len(rows))
	rate := make([]float64, len(rows))
	amount := make([]float64, len(rows))
	for i, row := range rows {
		kind[i] = row.kind
		if row.adjusts != nil {
			label := row.adjusts.Format("2006-01-02")
			adjusts[i] = &label
		}
		employeeID[i] = row.employeeID
		projectID[i] = row.projectID
		supplyBU[i] = row.supplyBU
		demandBU[i] = row.demandBU
		level[i] = row.level
		manmonths[i] = row.manmonths
		rate[i] = row.rate
		amount[i] = row.amount
	}
	_, err := q.Exec(ctx, `
		INSERT INTO settlement_lines (month, kind, adjusts_month, employee_id, project_id, supply_bu_id,
			demand_bu_id, base_level, manmonths, rate, amount)
		SELECT $1::date, l.kind, NULLIF(l.adjusts, '')::date, l.employee_id, l.project_id, l.supply_bu,
			l.demand_bu, l.level, l.manmonths, l.rate, l.amount
		FROM unnest($2::text[], $3::text[], $4::int[], $5::int[], $6::int[], $7::int[], $8::text[],
			$9::numeric[], $10::numeric[], $11::numeric[])
			AS l(kind, adjusts, employee_id, project_id, supply_bu, demand_bu, level, manmonths, rate, amount)`,
		rows[0].month, kind, adjusts, employeeID, projectID, supplyBU, demandBU, level, manmonths, rate, amount)
	if err != nil {
		return fmt.Errorf("failed to write the settlement lines: %w", err)
	}
	return nil
}

// selectLine reads a line with the names a screen shows.
const selectLine = `
	SELECT l.id, l.kind, COALESCE(to_char(l.adjusts_month, 'YYYY-MM'), ''),
		l.employee_id, COALESCE(e.name, ''), COALESCE(e.employee_no, ''),
		l.project_id, COALESCE(p.name, ''),
		l.supply_bu_id, COALESCE(s.name, ''), l.demand_bu_id, COALESCE(d.name, ''),
		l.base_level, l.manmonths, l.rate, l.amount, l.created_at
	FROM settlement_lines l
	LEFT JOIN employees e ON e.id = l.employee_id
	LEFT JOIN projects p ON p.id = l.project_id
	LEFT JOIN departments s ON s.id = l.supply_bu_id
	LEFT JOIN departments d ON d.id = l.demand_bu_id`

// lines reads the month's own lines - its regular ones and the adjustments its close made - regular first.
func (r *Repository) lines(ctx context.Context, q querier, month time.Time) ([]Line, error) {
	rows, err := q.Query(ctx, selectLine+`
		WHERE l.month = $1
		ORDER BY (l.kind = 'adjustment'), e.name, p.name, l.supply_bu_id, l.demand_bu_id, l.id`, month)
	if err != nil {
		return nil, fmt.Errorf("failed to read the settlement lines: %w", err)
	}
	defer rows.Close()

	lines := make([]Line, 0)
	for rows.Next() {
		l := Line{}
		err := rows.Scan(&l.ID, &l.Kind, &l.AdjustsMonth, &l.EmployeeID, &l.EmployeeName, &l.EmployeeNo,
			&l.ProjectID, &l.ProjectName, &l.SupplyBU.ID, &l.SupplyBU.Name, &l.DemandBU.ID, &l.DemandBU.Name,
			&l.BaseLevel, &l.ManMonths, &l.Rate, &l.Amount, &l.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan a settlement line: %w", err)
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

// recorded is what a closed month holds for one pair: the man-months of its regular line plus every adjustment that
// names it, and the level and rate it was priced with - the price of a closed month never changes.
type recorded struct {
	level     string
	rate      float64
	manmonths float64
}

// recordedLines reads what a closed month holds, per pair. The comparison a close makes is against these numbers,
// not against the month recalculated: the difference is what the adjustment line carries.
func (r *Repository) recordedLines(ctx context.Context, q querier, month time.Time) (map[lineKey]recorded, error) {
	rows, err := q.Query(ctx, `
		SELECT employee_id, project_id, supply_bu_id, demand_bu_id, base_level, rate, manmonths, kind
		FROM settlement_lines
		WHERE month = $1 OR adjusts_month = $1`, month)
	if err != nil {
		return nil, fmt.Errorf("failed to read the closed month's lines: %w", err)
	}
	defer rows.Close()

	out := make(map[lineKey]recorded)
	for rows.Next() {
		var (
			key       lineKey
			level     string
			rate      float64
			manmonths float64
			kind      string
		)
		if err := rows.Scan(&key.employeeID, &key.projectID, &key.supplyBU, &key.demandBU, &level, &rate, &manmonths, &kind); err != nil {
			return nil, fmt.Errorf("failed to scan a closed month's line: %w", err)
		}
		got := out[key]
		got.manmonths += manmonths
		if kind == KindRegular || got.level == "" {
			got.level = level
			got.rate = rate
		}
		out[key] = got
	}
	return out, rows.Err()
}

// kindBU is the kind of a top-level department: the unit a project belongs to and the unit a cost is charged to.
const kindBU = "bu"

// projectRow is a project as pricing needs it: the name a line shows and the BU that pays for it.
type projectRow struct {
	name string
	buID int
}

// deptRow is a department as pricing needs it: the name a line shows and the parent to walk to its BU.
type deptRow struct {
	name     string
	parentID int
	kind     string
}

// pricingData loads what a month's facts are priced against: the projects and the departments, both whole because a
// department's BU is its nearest ancestor of kind bu, and the rate of each level in effect on the month's first day.
func (r *Repository) pricingData(ctx context.Context, month time.Time) (map[int]projectRow, map[int]deptRow, map[string]float64, error) {
	projects := make(map[int]projectRow)
	rows, err := r.pool.Query(ctx, `SELECT id,name,bu_id FROM projects WHERE NOT EXISTS(SELECT 1 FROM settlement_context WHERE month=$1)
 UNION ALL SELECT x.id,x.name,x.bu_id FROM settlement_context c CROSS JOIN LATERAL jsonb_to_recordset(c.projects) x(id int,name text,bu_id int) WHERE c.month=$1`, month)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to read the projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id int
			p  projectRow
		)
		if err := rows.Scan(&id, &p.name, &p.buID); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to scan a project: %w", err)
		}
		projects[id] = p
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	departments := make(map[int]deptRow)
	rows, err = r.pool.Query(ctx, `SELECT id,name,COALESCE(parent_id,0),kind FROM departments WHERE NOT EXISTS(SELECT 1 FROM settlement_context WHERE month=$1)
 UNION ALL SELECT x.id,x.name,COALESCE(x.parent_id,0),x.kind FROM settlement_context c CROSS JOIN LATERAL jsonb_to_recordset(c.departments) x(id int,name text,parent_id int,kind text) WHERE c.month=$1`, month)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to read the departments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id int
			d  deptRow
		)
		if err := rows.Scan(&id, &d.name, &d.parentID, &d.kind); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to scan a department: %w", err)
		}
		departments[id] = d
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	// The price of a month is the newest row of the level whose valid_from is on or before its first day. Rows are
	// appended and always start later, so this answer for a closed month cannot change afterwards.
	rates := make(map[string]float64)
	rows, err = r.pool.Query(ctx, `
		SELECT DISTINCT ON (base_level) base_level, monthly_rate
		FROM internal_rate_cards
		WHERE valid_from <= $1
		ORDER BY base_level, valid_from DESC, id DESC`, month)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to read the rate cards: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			level string
			rate  float64
		)
		if err := rows.Scan(&level, &rate); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to scan a rate card: %w", err)
		}
		rates[level] = rate
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	return projects, departments, rates, nil
}

// busOf reads the BUs a person answers for: the BU their main department sits under, and every BU they lead. It is
// the reach of a BU leader - they read the pairs their own BU is one side of, and nothing else. The definition is
// shared with the permission layer (orgscope), so a leader sees the projects of exactly the BUs they settle.
func (r *Repository) busOf(ctx context.Context, employeeID int) ([]int, error) {
	return orgscope.BusinessUnitIDs(ctx, r.pool, employeeID)
}

func (r *Repository) correctContext(ctx context.Context, month time.Time, reason, actor string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var locked time.Time
	if err := tx.QueryRow(ctx, `SELECT month FROM settlement_periods WHERE month=$1 FOR UPDATE`, month).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.NotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO settlement_context_corrections(month,reason,actor,previous_projects,previous_departments)
 SELECT $1,$2,$3,c.projects,c.departments FROM (SELECT 1) seed LEFT JOIN settlement_context c ON c.month=$1`, month, reason, actor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO settlement_context(month,projects,departments) SELECT $1,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name,'bu_id',bu_id)) FROM projects),'[]'::jsonb),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name,'parent_id',parent_id,'kind',kind)) FROM departments),'[]'::jsonb)
 ON CONFLICT(month) DO UPDATE SET projects=EXCLUDED.projects,departments=EXCLUDED.departments`, month); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
