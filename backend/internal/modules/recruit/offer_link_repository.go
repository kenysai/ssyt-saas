package recruit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// linkOffer is an offer found by its link, with what the checks and the letter need.
type linkOffer struct {
	ID, CandidateID  int
	Status           OfferStatus
	TokenExpiry      time.Time
	Attempts         int
	CandidateName    string
	CandidatePhone   string
	CandidateDeleted bool
	CompanyName      string
	Snapshot         companySnapshot // zero when the offer has none
	hasSnapshot      bool
	Letter           OfferLetter // the offer's own fields; the company part is filled by letter()
	CreatedAt        time.Time
}

// LookupLink finds the offer whose link hash is hash: ErrOfferLinkInvalid when there is none. forUpdate also
// locks the offer row (the candidate's row has been locked first by the caller).
func (r *Repository) LookupLink(ctx context.Context, q Querier, hash []byte, forUpdate bool) (*linkOffer, error) {
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE OF o"
	}
	lo := &linkOffer{}
	var snapshot []byte
	l := &lo.Letter
	err := q.QueryRow(ctx, `
		SELECT o.id, o.candidate_id, o.status, o.offer_token_expiry, o.phone_verify_attempts, c.name, c.phone,
			c.deleted_at IS NOT NULL, o.company_name, o.company_snapshot, o.created_at,
			o.position, o.contract_years, o.probation_months, o.probation_salary_rate, o.salary_value, o.salary_text,
			o.salary_structure, o.social_insurance_note, o.benefits, to_char(o.onboard_date, 'YYYY-MM-DD'), o.onboard_time,
			o.work_location, o.work_hours, o.candidate_decided_at, CASE WHEN o.status = '已接受' THEN o.signature_data END
		FROM offers o JOIN candidates c ON c.id = o.candidate_id
		WHERE o.offer_token_hash = $1`+lock, hash).
		Scan(&lo.ID, &lo.CandidateID, &lo.Status, &lo.TokenExpiry, &lo.Attempts, &lo.CandidateName, &lo.CandidatePhone,
			&lo.CandidateDeleted, &lo.CompanyName, &snapshot, &lo.CreatedAt,
			&l.Position, &l.ContractYears, &l.ProbationMonths, &l.ProbationSalaryRate, &l.SalaryValue, &l.SalaryText,
			&l.SalaryStructure, &l.SocialInsuranceNote, &l.Benefits, &l.OnboardDate, &l.OnboardTime,
			&l.WorkLocation, &l.WorkHours, &l.CandidateDecidedAt, &l.SignatureData)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferLinkInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("look up offer link: %w", err)
	}
	if len(snapshot) > 0 {
		if err := json.Unmarshal(snapshot, &lo.Snapshot); err != nil {
			return nil, fmt.Errorf("read company snapshot of offer %d: %w", lo.ID, err)
		}
		lo.hasSnapshot = true
	}
	return lo, nil
}

// BumpAttempts counts one more wrong guess and returns how many there are now.
func (r *Repository) BumpAttempts(ctx context.Context, tx pgx.Tx, offerID int) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `UPDATE offers SET phone_verify_attempts = LEAST(phone_verify_attempts + 1, `+maxPhoneAttemptsSQL+`)
		WHERE id = $1 RETURNING phone_verify_attempts`, offerID).Scan(&n)
	return n, err
}

// ResetAttempts starts the guesses over after the right digits were given.
func (r *Repository) ResetAttempts(ctx context.Context, tx pgx.Tx, offerID int) error {
	_, err := tx.Exec(ctx, `UPDATE offers SET phone_verify_attempts = 0 WHERE id = $1`, offerID)
	return err
}

// MarkAcceptedByCandidate records the candidate's own acceptance with the signature (already normalised) and the
// address it came from.
func (r *Repository) MarkAcceptedByCandidate(ctx context.Context, tx pgx.Tx, offerID int, ip, signature string) error {
	_, err := tx.Exec(ctx, `UPDATE offers SET status = '已接受', candidate_decided_at = now(), candidate_ip = $2, signature_data = $3,
		updated_at = now() WHERE id = $1 AND status = '已发出'`, offerID, truncateRunes(ip, 64), signature)
	return err
}

// MarkDeclinedByCandidate records the candidate declining: the reason they gave and their note (empty = NULL).
func (r *Repository) MarkDeclinedByCandidate(ctx context.Context, tx pgx.Tx, offerID int, ip, reason, note string) error {
	_, err := tx.Exec(ctx, `UPDATE offers SET status = '已拒绝', candidate_decided_at = now(), candidate_ip = $2,
		rejection_reason = NULLIF($3, ''), candidate_note = NULLIF($4, ''), updated_at = now() WHERE id = $1 AND status = '已发出'`,
		offerID, truncateRunes(ip, 64), reason, note)
	return err
}
