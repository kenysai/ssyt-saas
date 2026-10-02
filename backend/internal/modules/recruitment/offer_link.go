package recruitment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	offerLinkTokenExpiry       = 7 * 24 * time.Hour
	offerLinkMaxVerifyAttempts = 5
)

var (
	ErrOfferLinkNotFound     = errors.New("offer link not found")
	ErrOfferLinkExpired      = errors.New("offer link expired")
	ErrOfferLinkNotSendable  = errors.New("offer must be sent before generating a self-service link")
	ErrOfferLinkNotActive    = errors.New("offer is not in a state that accepts candidate action")
	ErrOfferLinkTooManyTries = errors.New("too many verification attempts, please contact HR for a new link")
	ErrOfferLinkWrongPhone   = errors.New("phone digits do not match")
)

// OfferLinkMeta is the minimal public payload for the link's landing page,
// shown before phone verification (rims-bodao's /meta endpoint).
type OfferLinkMeta struct {
	MaskedPhone string `json:"masked_phone"`
}

// OfferLinkVerifyResult is returned after a successful phone verification.
type OfferLinkVerifyResult struct {
	CandidateName string      `json:"candidate_name"`
	Position      string      `json:"position"`
	ReadOnly      bool        `json:"readonly"`
	Status        OfferStatus `json:"status"`
}

// OfferLinkDetail is the full offer content shown after verification.
type OfferLinkDetail struct {
	CandidateName      string      `json:"candidate_name"`
	Position           string      `json:"position"`
	Salary             float64     `json:"salary"`
	Currency           string      `json:"currency"`
	SalaryFrequency    string      `json:"salary_frequency"`
	Bonus              *float64    `json:"bonus,omitempty"`
	StartDate          *time.Time  `json:"start_date,omitempty"`
	ProbationMonths    *int        `json:"probation_months,omitempty"`
	WorkLocation       *string     `json:"work_location,omitempty"`
	Benefits           *string     `json:"benefits,omitempty"`
	Status             OfferStatus `json:"status"`
	CandidateDecidedAt *time.Time  `json:"candidate_decided_at,omitempty"`
}

type OfferLinkAcceptRequest struct {
	Phone4        string `json:"phone4"`
	SignatureData string `json:"signature_data"`
}

type OfferLinkDeclineRequest struct {
	Phone4 string `json:"phone4"`
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note,omitempty"`
}

// GenerateOfferLink creates (or refreshes) a candidate self-service token for
// an offer that has already been sent, valid for 7 days, mirroring
// rims-bodao's offers.py::generate_link.
func (s *Service) GenerateOfferLink(ctx context.Context, offerID int) (string, time.Time, error) {
	offer, err := s.repo.GetOfferByID(ctx, offerID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return "", time.Time{}, ErrOfferNotFound
	}
	if offer.Status != OfferStatusSent {
		return "", time.Time{}, ErrOfferLinkNotSendable
	}

	token, err := randomOfferToken()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to generate token: %w", err)
	}
	expiry := time.Now().Add(offerLinkTokenExpiry)

	if err := s.repo.SetOfferToken(ctx, offerID, token, expiry); err != nil {
		return "", time.Time{}, fmt.Errorf("failed to save offer token: %w", err)
	}

	return token, expiry, nil
}

// GetOfferLinkMeta returns the masked-phone hint shown before verification.
func (s *Service) GetOfferLinkMeta(ctx context.Context, token string) (*OfferLinkMeta, error) {
	_, candidate, err := s.getOfferByTokenWithCandidate(ctx, token)
	if err != nil {
		return nil, err
	}

	return &OfferLinkMeta{MaskedPhone: maskedPhone(candidate.Phone)}, nil
}

// VerifyOfferLinkPhone checks the candidate's phone mid-4-digits against the
// offer, enforcing the 5-attempt limit, and returns the candidate/position
// summary on success. Offers already accepted/declined are still viewable
// read-only (candidate may want to review what they submitted).
func (s *Service) VerifyOfferLinkPhone(ctx context.Context, token, phone4 string) (*OfferLinkVerifyResult, error) {
	offer, candidate, err := s.getOfferByTokenWithCandidate(ctx, token)
	if err != nil {
		return nil, err
	}

	readOnly := false
	switch offer.Status {
	case OfferStatusAccepted, OfferStatusDeclined:
		readOnly = true
	case OfferStatusSent:
		// proceeds to verification below
	default:
		return nil, ErrOfferLinkNotActive
	}

	if err := s.verifyOfferPhone(ctx, offer, candidate, phone4); err != nil {
		return nil, err
	}

	return &OfferLinkVerifyResult{
		CandidateName: candidate.Name,
		Position:      offer.PositionTitle,
		ReadOnly:      readOnly,
		Status:        offer.Status,
	}, nil
}

// GetOfferLinkDetail returns the full offer content after phone verification.
func (s *Service) GetOfferLinkDetail(ctx context.Context, token, phone4 string) (*OfferLinkDetail, error) {
	offer, candidate, err := s.getOfferByTokenWithCandidate(ctx, token)
	if err != nil {
		return nil, err
	}

	if err := s.verifyOfferPhone(ctx, offer, candidate, phone4); err != nil {
		return nil, err
	}

	return &OfferLinkDetail{
		CandidateName:      candidate.Name,
		Position:           offer.PositionTitle,
		Salary:             offer.Salary,
		Currency:           offer.Currency,
		SalaryFrequency:    offer.SalaryFrequency,
		Bonus:              offer.Bonus,
		StartDate:          offer.StartDate,
		ProbationMonths:    offer.ProbationMonths,
		WorkLocation:       offer.WorkLocation,
		Benefits:           offer.Benefits,
		Status:             offer.Status,
		CandidateDecidedAt: offer.CandidateDecidedAt,
	}, nil
}

// AcceptOfferLink records the candidate's self-service acceptance: phone
// verification, e-signature capture, IP audit, and the same candidate/offer
// status transitions as the HR-initiated AcceptOffer.
func (s *Service) AcceptOfferLink(ctx context.Context, token string, req *OfferLinkAcceptRequest, clientIP string) error {
	offer, candidate, err := s.getOfferByTokenWithCandidate(ctx, token)
	if err != nil {
		return err
	}
	if offer.Status != OfferStatusSent {
		return ErrOfferLinkNotActive
	}
	if err := s.verifyOfferPhone(ctx, offer, candidate, req.Phone4); err != nil {
		return err
	}

	err = s.repo.withTx(ctx, func(tx *Repository) error {
		// Guarded on status='sent': a concurrent second submit fails here
		// instead of re-running the hire side effects.
		if err := tx.AcceptOfferSelfService(ctx, offer.ID, req.SignatureData, clientIP); err != nil {
			return err
		}
		if err := hireForOffer(ctx, tx, offer); err != nil {
			return err
		}
		return tx.CreateTrackLog(ctx, &CandidateTrackLog{
			CandidateID: candidate.ID,
			Action:      "offer_accepted_self_service",
			Note:        strPtr("候选人通过自助链接接受 Offer 并完成电子签名"),
			CreatedAt:   time.Now(),
		})
	})
	if errors.Is(err, ErrOfferNotPending) {
		return ErrOfferLinkNotActive
	}
	if err != nil {
		return fmt.Errorf("failed to accept offer: %w", err)
	}
	return nil
}

// DeclineOfferLink records the candidate's self-service decline.
func (s *Service) DeclineOfferLink(ctx context.Context, token string, req *OfferLinkDeclineRequest, clientIP string) error {
	offer, candidate, err := s.getOfferByTokenWithCandidate(ctx, token)
	if err != nil {
		return err
	}
	if offer.Status != OfferStatusSent {
		return ErrOfferLinkNotActive
	}
	if err := s.verifyOfferPhone(ctx, offer, candidate, req.Phone4); err != nil {
		return err
	}

	note := "候选人通过自助链接拒绝 Offer"
	if req.Reason != "" {
		note += fmt.Sprintf("，原因：%s", req.Reason)
	}

	err = s.repo.withTx(ctx, func(tx *Repository) error {
		if err := tx.DeclineOfferSelfService(ctx, offer.ID, req.Reason, req.Note, clientIP); err != nil {
			return err
		}
		if err := tx.UpdateApplicationStatus(ctx, offer.ApplicationID, CandidateStatusRejected); err != nil {
			return err
		}
		if err := tx.UpdateCandidateStatus(ctx, candidate.ID, CandidateStatusRejected); err != nil {
			return err
		}
		return tx.CreateTrackLog(ctx, &CandidateTrackLog{
			CandidateID: candidate.ID,
			Action:      "offer_declined_self_service",
			Note:        &note,
			CreatedAt:   time.Now(),
		})
	})
	if errors.Is(err, ErrOfferNotPending) {
		return ErrOfferLinkNotActive
	}
	if err != nil {
		return fmt.Errorf("failed to decline offer: %w", err)
	}
	return nil
}

// getOfferByTokenWithCandidate resolves a token to its offer + candidate,
// checking expiry. Both are always non-nil on a nil error.
func (s *Service) getOfferByTokenWithCandidate(ctx context.Context, token string) (*Offer, *Candidate, error) {
	offer, err := s.repo.GetOfferByToken(ctx, token)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get offer by token: %w", err)
	}
	if offer == nil {
		return nil, nil, ErrOfferLinkNotFound
	}
	if offer.OfferTokenExpiry != nil && offer.OfferTokenExpiry.Before(time.Now()) {
		return nil, nil, ErrOfferLinkExpired
	}

	app, err := s.repo.GetApplicationByID(ctx, offer.ApplicationID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get application: %w", err)
	}
	if app == nil {
		return nil, nil, ErrOfferLinkNotFound
	}
	candidate, err := s.repo.GetCandidateByID(ctx, app.CandidateID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, nil, ErrOfferLinkNotFound
	}

	return offer, candidate, nil
}

// verifyOfferPhone checks phone4 against the candidate's phone mid-4-digits,
// enforcing the attempt limit and resetting it on success.
func (s *Service) verifyOfferPhone(ctx context.Context, offer *Offer, candidate *Candidate, phone4 string) error {
	if offer.PhoneVerifyAttempts >= offerLinkMaxVerifyAttempts {
		return ErrOfferLinkTooManyTries
	}

	if midFourDigits(candidate.Phone) != phone4 {
		// If the attempt can't be recorded, fail closed rather than let the
		// 5-attempt limit be bypassed.
		if err := s.repo.IncrementOfferPhoneVerifyAttempts(ctx, offer.ID); err != nil {
			return fmt.Errorf("failed to record verify attempt: %w", err)
		}
		return ErrOfferLinkWrongPhone
	}

	if offer.PhoneVerifyAttempts > 0 {
		if err := s.repo.ResetOfferPhoneVerifyAttempts(ctx, offer.ID); err != nil {
			zap.L().Warn("failed to reset offer phone verify attempts", zap.Int("offer_id", offer.ID), zap.Error(err))
		}
	}
	return nil
}

// maskedPhone shows first3+****+last4, e.g. "138****5678".
func maskedPhone(phone string) string {
	if len(phone) < 7 {
		return "****"
	}
	return phone[:3] + "****" + phone[7:]
}

// midFourDigits returns digits 4-7 (0-indexed 3:7) of a phone number, the
// verification code rims-bodao uses instead of the more common last-4.
func midFourDigits(phone string) string {
	if len(phone) < 7 {
		return phone
	}
	return phone[3:7]
}

func randomOfferToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Repository methods for offer self-service links.

func (r *Repository) GetOfferByToken(ctx context.Context, token string) (*Offer, error) {
	query := `
		SELECT id, application_id, status, position_title, department_id, salary, currency,
			salary_frequency, bonus, start_date, probation_months, work_location, benefits, notes,
			sent_at, expires_at, responded_at, created_by, created_at, updated_at, deleted_at,
			offer_token, offer_token_expiry, phone_verify_attempts, candidate_decided_at,
			candidate_ip, signature_data, candidate_note, decline_reason
		FROM offers WHERE offer_token = $1 AND deleted_at IS NULL
	`

	offer := &Offer{}
	err := r.db.QueryRow(ctx, query, token).Scan(
		&offer.ID, &offer.ApplicationID, &offer.Status, &offer.PositionTitle, &offer.DepartmentID,
		&offer.Salary, &offer.Currency, &offer.SalaryFrequency, &offer.Bonus,
		&offer.StartDate, &offer.ProbationMonths, &offer.WorkLocation, &offer.Benefits, &offer.Notes,
		&offer.SentAt, &offer.ExpiresAt, &offer.RespondedAt, &offer.CreatedBy,
		&offer.CreatedAt, &offer.UpdatedAt, &offer.DeletedAt,
		&offer.OfferToken, &offer.OfferTokenExpiry, &offer.PhoneVerifyAttempts, &offer.CandidateDecidedAt,
		&offer.CandidateIP, &offer.SignatureData, &offer.CandidateNote, &offer.DeclineReason,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get offer by token: %w", err)
	}
	return offer, nil
}

func (r *Repository) SetOfferToken(ctx context.Context, offerID int, token string, expiry time.Time) error {
	query := `
		UPDATE offers SET offer_token = $2, offer_token_expiry = $3, phone_verify_attempts = 0, updated_at = $4
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.db.Exec(ctx, query, offerID, token, expiry, time.Now())
	if err != nil {
		return fmt.Errorf("failed to set offer token: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrOfferNotFound
	}
	return nil
}

func (r *Repository) IncrementOfferPhoneVerifyAttempts(ctx context.Context, offerID int) error {
	_, err := r.db.Exec(ctx, `UPDATE offers SET phone_verify_attempts = phone_verify_attempts + 1 WHERE id = $1 AND deleted_at IS NULL`, offerID)
	return err
}

func (r *Repository) ResetOfferPhoneVerifyAttempts(ctx context.Context, offerID int) error {
	_, err := r.db.Exec(ctx, `UPDATE offers SET phone_verify_attempts = 0 WHERE id = $1 AND deleted_at IS NULL`, offerID)
	return err
}

func (r *Repository) AcceptOfferSelfService(ctx context.Context, offerID int, signatureData, clientIP string) error {
	query := `
		UPDATE offers SET status = $2, candidate_decided_at = $3, candidate_ip = $4,
			signature_data = $5, responded_at = $3, updated_at = $3
		WHERE id = $1 AND status = $6 AND deleted_at IS NULL
	`
	now := time.Now()
	result, err := r.db.Exec(ctx, query, offerID, OfferStatusAccepted, now, clientIP, signatureData, OfferStatusSent)
	if err != nil {
		return fmt.Errorf("failed to accept offer: %w", err)
	}
	if result.RowsAffected() == 0 {
		return r.offerMissingOrNotPending(ctx, offerID)
	}
	return nil
}

func (r *Repository) DeclineOfferSelfService(ctx context.Context, offerID int, reason, note, clientIP string) error {
	query := `
		UPDATE offers SET status = $2, candidate_decided_at = $3, candidate_ip = $4,
			decline_reason = $5, candidate_note = $6, responded_at = $3, updated_at = $3
		WHERE id = $1 AND status = $7 AND deleted_at IS NULL
	`
	now := time.Now()
	result, err := r.db.Exec(ctx, query, offerID, OfferStatusDeclined, now, clientIP, reason, note, OfferStatusSent)
	if err != nil {
		return fmt.Errorf("failed to decline offer: %w", err)
	}
	if result.RowsAffected() == 0 {
		return r.offerMissingOrNotPending(ctx, offerID)
	}
	return nil
}
