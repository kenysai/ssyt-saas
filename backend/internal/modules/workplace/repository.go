package workplace

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/district"
	"github.com/dgt-saas/backend/internal/modules/employment"
	"github.com/dgt-saas/backend/internal/pkg/pinyinsort"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var selectWorkplace = `
	SELECT w.id, w.company_id, COALESCE(c.name, ''), w.client_id, COALESCE(cl.name, ''), COALESCE(cl.short_name, ''), w.name, w.type, w.address, w.district_code,
		w.is_active, w.offer_salary_structure, w.offer_social_insurance_note,
		(SELECT COUNT(*) FROM employees e WHERE e.workplace_id = w.id AND ` + employment.EmployedOn("e", employment.TodaySQL) + `),
		w.created_at, w.updated_at
	FROM workplaces w
	LEFT JOIN companies c ON c.id = w.company_id
	LEFT JOIN clients cl ON cl.id = w.client_id`

func scanWorkplace(row pgx.Row) (*Workplace, error) {
	w := &Workplace{}
	err := row.Scan(&w.ID, &w.CompanyID, &w.CompanyName, &w.ClientID, &w.ClientName, &w.ClientShortName, &w.Name, &w.Type, &w.Address, &w.DistrictCode,
		&w.IsActive, &w.OfferSalaryStructure, &w.OfferSocialInsuranceNote, &w.EmployeeCount, &w.CreatedAt, &w.UpdatedAt)
	return w, err
}

// loadDistricts fills DistrictName and DistrictNameEn on the given workplaces with one query, through the district
// package, so a workplace words a stored code the way an employee, a candidate and a vacancy do.
func (r *Repository) loadDistricts(ctx context.Context, items ...*Workplace) error {
	codes := make([]string, 0, len(items))
	for _, w := range items {
		if w.DistrictCode != nil {
			codes = append(codes, *w.DistrictCode)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	names, err := district.NamesOf(ctx, r.pool, codes)
	if err != nil {
		return err
	}
	for _, w := range items {
		if w.DistrictCode == nil {
			continue
		}
		if name, ok := names[*w.DistrictCode]; ok {
			zh := name.Zh
			w.DistrictName = &zh
			w.DistrictNameEn = name.En
		}
	}
	return nil
}

// likeEscaper makes user text literal inside ILIKE.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (r *Repository) List(ctx context.Context, f Filter) ([]*Workplace, error) {
	conds := []string{"w.deleted_at IS NULL"}
	var args []any
	if f.CompanyID != nil {
		args = append(args, *f.CompanyID)
		conds = append(conds, fmt.Sprintf("w.company_id = $%d", len(args)))
	}
	if f.Active != nil {
		args = append(args, *f.Active)
		conds = append(conds, fmt.Sprintf("w.is_active = $%d", len(args)))
	}
	if f.Query != "" {
		// text_key on both sides: the same folding of case and whitespace as the stored names and their unique
		// index. Escaping commutes with it (it touches neither case nor whitespace).
		args = append(args, likeEscaper.Replace(f.Query))
		conds = append(conds, fmt.Sprintf("%s LIKE '%%' || %s || '%%'", textkey.SQL("w.name"), textkey.SQL(fmt.Sprintf("$%d", len(args)))))
	}
	rows, err := r.pool.Query(ctx, selectWorkplace+" WHERE "+strings.Join(conds, " AND ")+" ORDER BY "+OrderBy("w"), args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list workplaces: %w", err)
	}
	defer rows.Close()
	items := make([]*Workplace, 0)
	for rows.Next() {
		w, err := scanWorkplace(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan workplace: %w", err)
		}
		items = append(items, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.loadDistricts(ctx, items...); err != nil {
		return nil, err
	}
	return items, nil
}

// OrderBy is the order of every workplace list or choice: 我司 first, then the name in pinyin order (sort_key, see
// pinyinsort.Key), then the name and the id so ties are stable. The texts are compared byte-wise (COLLATE "C"): the
// key is built to be read that way (a space sorts before every letter, so xi an stands before xia men), and a
// database collation would ignore the spaces and order the names by whatever the server was created with.
func OrderBy(alias string) string {
	return fmt.Sprintf(`%[1]s.type <> 'own', %[1]s.sort_key COLLATE "C", %[1]s.name COLLATE "C", %[1]s.id`, alias)
}

// RefreshSortKeys stores the sort key of every live workplace whose key is not the one pinyinsort.Key computes now:
// the rows that existed before migration 000057 (an empty key) and every row after a change of the corrections. It is run
// when the backend starts; it only writes the rows that differ, so running it again (or on two instances) is harmless.
// A row renamed meanwhile is left alone (its rename stored its own key).
func RefreshSortKeys(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `SELECT id, name, sort_key FROM workplaces WHERE deleted_at IS NULL`)
	if err != nil {
		return 0, fmt.Errorf("failed to read workplace sort keys: %w", err)
	}
	type stale struct {
		id        int
		name, key string
	}
	var todo []stale
	for rows.Next() {
		var s stale
		var stored string
		if err := rows.Scan(&s.id, &s.name, &stored); err != nil {
			rows.Close()
			return 0, err
		}
		if s.key = pinyinsort.Key(s.name); s.key != stored {
			todo = append(todo, s)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, s := range todo {
		tag, err := pool.Exec(ctx, `UPDATE workplaces SET sort_key = $3 WHERE id = $1 AND name = $2`, s.id, s.name, s.key)
		if err != nil {
			return n, fmt.Errorf("failed to store the sort key of workplace %d: %w", s.id, err)
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (r *Repository) get(ctx context.Context, q queryRower, id int) (*Workplace, error) {
	w, err := scanWorkplace(q.QueryRow(ctx, selectWorkplace+` WHERE w.id = $1 AND w.deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return w, err
}

func (r *Repository) Get(ctx context.Context, id int) (*Workplace, error) {
	w, err := r.get(ctx, r.pool, id)
	if err != nil {
		return nil, err
	}
	if err := r.loadDistricts(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

func pgCode(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

// checkOwner refuses an owner that is missing or soft-deleted: the foreign key alone would accept a deleted one.
func (r *Repository) checkOwner(ctx context.Context, companyID, clientID *int) error {
	var one int
	if companyID != nil {
		if err := r.pool.QueryRow(ctx, `SELECT 1 FROM companies WHERE id = $1 AND deleted_at IS NULL`, *companyID).Scan(&one); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrCompanyNotFound
			}
			return err
		}
		return nil
	}
	if err := r.pool.QueryRow(ctx, `SELECT 1 FROM clients WHERE id = $1 AND deleted_at IS NULL`, *clientID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrClientNotFound
		}
		return err
	}
	return nil
}

func (r *Repository) Create(ctx context.Context, companyID, clientID *int, n *normalized, active bool) (*Workplace, error) {
	if err := r.checkOwner(ctx, companyID, clientID); err != nil {
		return nil, err
	}
	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO workplaces (company_id, client_id, name, sort_key, type, address, district_code, is_active, offer_salary_structure, offer_social_insurance_note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		companyID, clientID, n.Name, pinyinsort.Key(n.Name), *n.Type, *n.Address, n.DistrictCode, active, *n.OfferSalaryStructure, *n.OfferSocialInsuranceNote).Scan(&id)
	if err != nil {
		if code, constraint := pgCode(err); code == "23505" {
			return nil, ErrDuplicateName
		} else if constraint == "workplaces_district_code_fkey" {
			return nil, ErrDistrictUnknown
		} else if code == "23503" {
			return nil, ErrCompanyNotFound
		}
		return nil, fmt.Errorf("failed to create workplace: %w", err)
	}
	return r.Get(ctx, id)
}

func (r *Repository) Update(ctx context.Context, id int, companyID, clientID *int, n *normalized, active bool) (*Workplace, error) {
	if err := r.checkOwner(ctx, companyID, clientID); err != nil {
		return nil, err
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE workplaces SET company_id = $9, client_id = $10, name = $2, sort_key = $6, type = COALESCE($3, type), address = COALESCE($4, address), district_code = $11, is_active = $5,
			offer_salary_structure = COALESCE($7, offer_salary_structure),
			offer_social_insurance_note = COALESCE($8, offer_social_insurance_note), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`,
		id, n.Name, n.Type, n.Address, active, pinyinsort.Key(n.Name), n.OfferSalaryStructure, n.OfferSocialInsuranceNote, companyID, clientID, n.DistrictCode)
	if err != nil {
		if code, constraint := pgCode(err); code == "23505" {
			return nil, ErrDuplicateName
		} else if constraint == "workplaces_district_code_fkey" {
			return nil, ErrDistrictUnknown
		}
		return nil, fmt.Errorf("failed to update workplace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.Get(ctx, id)
}

// Delete soft-deletes a workplace nobody works at. The row lock makes the count and the delete one step
// against a concurrent change of the workplace itself. The count is every record, not only the people employed
// today: a former employee's record still points here.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var locked int
	if err := tx.QueryRow(ctx, `SELECT id FROM workplaces WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM employees WHERE workplace_id = $1 AND deleted_at IS NULL`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrHasEmployees
	}
	if _, err := tx.Exec(ctx, `UPDATE workplaces SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
