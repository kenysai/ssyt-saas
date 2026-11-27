package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The SQL of offers (HR side). The candidate an offer belongs to is locked first by the service, then the offer.

const offerSelect = `
	SELECT o.id, o.candidate_id, o.status, o.company_id, o.company_name, o.company_snapshot, o.workplace_id, w.name,
		o.position, o.base, o.contract_years, o.onboard_time, o.work_hours, o.salary_text, o.salary_value,
		o.salary_structure, o.probation_months, o.probation_salary_rate, o.social_insurance_note, o.benefits,
		to_char(o.onboard_date, 'YYYY-MM-DD'), o.work_location, o.notes,
		o.rejection_reason, o.rejection_note, o.candidate_note, o.candidate_decided_at,
		o.signature_data IS NOT NULL, o.signature_data, o.offer_token_expiry, o.phone_verify_attempts >= ` + maxPhoneAttemptsSQL + `,
		o.created_by_user_id, u.name, o.created_at, o.updated_at
	FROM offers o
	LEFT JOIN workplaces w ON w.id = o.workplace_id
	LEFT JOIN users u ON u.id = o.created_by_user_id`

func scanOffer(row pgx.Row) (*Offer, error) {
	o := &Offer{}
	var snapshot []byte
	err := row.Scan(&o.ID, &o.CandidateID, &o.Status, &o.CompanyID, &o.CompanyName, &snapshot, &o.WorkplaceID, &o.WorkplaceName,
		&o.Position, &o.Base, &o.ContractYears, &o.OnboardTime, &o.WorkHours, &o.SalaryText, &o.SalaryValue,
		&o.SalaryStructure, &o.ProbationMonths, &o.ProbationSalaryRate, &o.SocialInsuranceNote, &o.Benefits,
		&o.OnboardDate, &o.WorkLocation, &o.Notes,
		&o.RejectionReason, &o.RejectionNote, &o.CandidateNote, &o.CandidateDecidedAt,
		&o.HasSignature, &o.SignatureData, &o.LinkExpiresAt, &o.LinkLocked,
		&o.CreatedByUserID, &o.CreatedByName, &o.CreatedAt, &o.UpdatedAt)
	if len(snapshot) > 0 {
		o.CompanySnapshot = json.RawMessage(snapshot)
	}
	return o, err
}

// ListOffers lists a candidate's offers, newest first.
func (r *Repository) ListOffers(ctx context.Context, candidateID int) ([]Offer, error) {
	rows, err := r.pool.Query(ctx, offerSelect+` WHERE o.candidate_id = $1 ORDER BY o.created_at DESC, o.id DESC`, candidateID)
	if err != nil {
		return nil, fmt.Errorf("list offers: %w", err)
	}
	defer rows.Close()
	out := []Offer{}
	for rows.Next() {
		o, err := scanOffer(rows)
		if err != nil {
			return nil, fmt.Errorf("scan offer: %w", err)
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}

// GetOffer reads one offer of a candidate.
func (r *Repository) GetOffer(ctx context.Context, q Querier, candidateID, offerID int) (*Offer, error) {
	o, err := scanOffer(q.QueryRow(ctx, offerSelect+` WHERE o.id = $1 AND o.candidate_id = $2`, offerID, candidateID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferNotFound
	}
	return o, err
}

// offerRow is an offer locked for a change: its status and the fields HR edits.
type offerRow struct {
	ID     int
	Status OfferStatus
	offerFields
	CompanyName string
}

// LockOffer takes an offer of a candidate FOR UPDATE inside tx.
func (r *Repository) LockOffer(ctx context.Context, tx pgx.Tx, candidateID, offerID int) (*offerRow, error) {
	o := &offerRow{}
	err := tx.QueryRow(ctx, `
		SELECT id, status, company_id, company_name, workplace_id, position, base, contract_years, onboard_time, work_hours,
			salary_text, salary_value, salary_structure, probation_months, probation_salary_rate, social_insurance_note,
			benefits, onboard_date, work_location, notes
		FROM offers WHERE id = $1 AND candidate_id = $2 FOR UPDATE`, offerID, candidateID).
		Scan(&o.ID, &o.Status, &o.CompanyID, &o.CompanyName, &o.WorkplaceID, &o.Position, &o.Base, &o.ContractYears, &o.OnboardTime,
			&o.WorkHours, &o.SalaryText, &o.SalaryValue, &o.SalaryStructure, &o.ProbationMonths, &o.ProbationSalaryRate,
			&o.SocialInsuranceNote, &o.Benefits, &o.OnboardDate, &o.WorkLocation, &o.Notes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock offer: %w", err)
	}
	return o, nil
}

// issuer is a company that may issue an offer, as of the moment it was read.
type issuer struct {
	ID          int
	LegalName   string
	DisplayName string
	HRPhone     string
	PayrollBank string
	Internship  string
	ValidDays   *int
	Documents   string
}

func (i *issuer) snapshot() companySnapshot {
	return companySnapshot{CompanyID: i.ID, LegalName: i.LegalName, DisplayName: i.DisplayName, HRPhone: i.HRPhone,
		PayrollBank: i.PayrollBank, InternshipClause: i.Internship, ValidDays: i.ValidDays, Documents: i.Documents}
}

// LockIssuer reads a company that is live and enabled, FOR SHARE: while the offer is being written the company
// cannot be deleted (company.Repository.Delete takes the row FOR UPDATE and then counts offers). nil when there
// is no such company.
func (r *Repository) LockIssuer(ctx context.Context, tx pgx.Tx, companyID int) (*issuer, error) {
	c := &issuer{}
	err := tx.QueryRow(ctx, `
		SELECT id, name, COALESCE(NULLIF(display_name, ''), name), hr_phone, offer_payroll_bank, offer_internship_clause,
			offer_valid_days, offer_documents
		FROM companies WHERE id = $1 AND deleted_at IS NULL AND is_active FOR SHARE`, companyID).
		Scan(&c.ID, &c.LegalName, &c.DisplayName, &c.HRPhone, &c.PayrollBank, &c.Internship, &c.ValidDays, &c.Documents)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

// WorkplaceUsable reports whether the workplace is live and enabled. It belongs to a company or a client, either
// way any offer may be placed there.
func (r *Repository) WorkplaceUsable(ctx context.Context, tx pgx.Tx, workplaceID int) (bool, error) {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM workplaces WHERE id = $1 AND deleted_at IS NULL AND is_active`,
		workplaceID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// InsertOffer stores a new draft and returns its id.
func (r *Repository) InsertOffer(ctx context.Context, tx pgx.Tx, candidateID int, companyName string, f offerFields, createdBy string) (int, error) {
	var id int
	err := tx.QueryRow(ctx, `
		INSERT INTO offers (candidate_id, company_id, company_name, workplace_id, position, base, contract_years, onboard_time,
			work_hours, salary_text, salary_value, salary_structure, probation_months, probation_salary_rate,
			social_insurance_note, benefits, onboard_date, work_location, notes, created_by_user_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20) RETURNING id`,
		candidateID, f.CompanyID, companyName, f.WorkplaceID, f.Position, f.Base, f.ContractYears, f.OnboardTime, f.WorkHours,
		f.SalaryText, f.SalaryValue, f.SalaryStructure, f.ProbationMonths, f.ProbationSalaryRate, f.SocialInsuranceNote,
		f.Benefits, f.OnboardDate, f.WorkLocation, f.Notes, createdBy).Scan(&id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return 0, ErrOfferWorkplaceInvalid
		}
		return 0, fmt.Errorf("insert offer: %w", err)
	}
	return id, nil
}

// UpdateOffer writes the fields of a draft.
func (r *Repository) UpdateOffer(ctx context.Context, tx pgx.Tx, id int, companyName string, f offerFields) error {
	_, err := tx.Exec(ctx, `
		UPDATE offers SET company_id = $2, company_name = $3, workplace_id = $4, position = $5, base = $6, contract_years = $7,
			onboard_time = $8, work_hours = $9, salary_text = $10, salary_value = $11, salary_structure = $12,
			probation_months = $13, probation_salary_rate = $14, social_insurance_note = $15, benefits = $16,
			onboard_date = $17, work_location = $18, notes = $19, updated_at = now()
		WHERE id = $1 AND status = '草稿'`,
		id, f.CompanyID, companyName, f.WorkplaceID, f.Position, f.Base, f.ContractYears, f.OnboardTime, f.WorkHours,
		f.SalaryText, f.SalaryValue, f.SalaryStructure, f.ProbationMonths, f.ProbationSalaryRate, f.SocialInsuranceNote,
		f.Benefits, f.OnboardDate, f.WorkLocation, f.Notes)
	if err != nil {
		if isForeignKeyViolation(err) {
			return ErrOfferWorkplaceInvalid
		}
		return fmt.Errorf("update offer: %w", err)
	}
	return nil
}

// DeleteOffer removes a draft for good (the table has no deleted_at).
func (r *Repository) DeleteOffer(ctx context.Context, tx pgx.Tx, id int) error {
	_, err := tx.Exec(ctx, `DELETE FROM offers WHERE id = $1 AND status = '草稿'`, id)
	return err
}

// MarkSent freezes the company snapshot and the display name and sets the status 已发出.
func (r *Repository) MarkSent(ctx context.Context, tx pgx.Tx, id int, snap companySnapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE offers SET status = '已发出', company_snapshot = $2, company_name = $3, updated_at = now()
		WHERE id = $1 AND status = '草稿'`, id, raw, snap.DisplayName)
	return err
}

// SetOfferStatus moves an offer to a status that needs nothing else written (a withdrawal).
func (r *Repository) SetOfferStatus(ctx context.Context, tx pgx.Tx, id int, to OfferStatus) error {
	_, err := tx.Exec(ctx, `UPDATE offers SET status = $2, updated_at = now() WHERE id = $1`, id, string(to))
	return err
}

// MarkAcceptedByHR sets 已接受 without a decision time or signature: HR recorded it.
func (r *Repository) MarkAcceptedByHR(ctx context.Context, tx pgx.Tx, id int) error {
	return r.SetOfferStatus(ctx, tx, id, OfferAccepted)
}

// MarkRejectedByHR sets 已拒绝 with the reason and note HR recorded (empty = NULL).
func (r *Repository) MarkRejectedByHR(ctx context.Context, tx pgx.Tx, id int, reason, note string) error {
	_, err := tx.Exec(ctx, `UPDATE offers SET status = '已拒绝', rejection_reason = NULLIF($2, ''), rejection_note = NULLIF($3, ''),
		updated_at = now() WHERE id = $1`, id, reason, note)
	return err
}

// SetLink stores the hash of a new link token (replacing the previous one) and clears the failed guesses.
func (r *Repository) SetLink(ctx context.Context, tx pgx.Tx, id int, hash []byte, expires time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE offers SET offer_token_hash = $2, offer_token_expiry = $3, phone_verify_attempts = 0,
		updated_at = now() WHERE id = $1 AND status = '已发出'`, id, hash, expires)
	return err
}

// HasSentOffer says whether the candidate has an offer that is out (已发出) and not yet decided.
func (r *Repository) HasSentOffer(ctx context.Context, q Querier, candidateID int) (bool, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM offers WHERE candidate_id = $1 AND status = $2`, candidateID, string(OfferSent)).Scan(&n)
	return n > 0, err
}

// AcceptedOfferIDs are the offers the candidate accepted, oldest first (a rejection has to void them).
func (r *Repository) AcceptedOfferIDs(ctx context.Context, tx pgx.Tx, candidateID int) ([]int, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM offers WHERE candidate_id = $1 AND status = $2 ORDER BY id`,
		candidateID, string(OfferAccepted))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
