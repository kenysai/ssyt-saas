package company

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/jackc/pgx/v5"
)

// FormatEmployeeNo builds prefix + zero-padded number. A number longer than
// width is never truncated.
func FormatEmployeeNo(prefix string, width, n int) string {
	return fmt.Sprintf("%s%0*d", prefix, width, n)
}

// NextFreeEmployeeNo returns the first number from next onward that the
// exists callback does not report as taken. It returns the formatted number and the sequence
// value following it.
func NextFreeEmployeeNo(prefix string, width, next int, exists func(string) (bool, error)) (string, int, error) {
	for i := 0; i < 100000; i++ {
		no := FormatEmployeeNo(prefix, width, next)
		taken, err := exists(no)
		if err != nil {
			return "", 0, err
		}
		if !taken {
			return no, next + 1, nil
		}
		next++
	}
	return "", 0, ErrEmployeeNoExhausted
}

// Querier is satisfied by pgx.Tx and *pgxpool.Pool.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SyncedCompanyID returns the id of the WeCom-synced company (0 if none).
func SyncedCompanyID(ctx context.Context, q Querier) (int, error) {
	var id int
	err := q.QueryRow(ctx, `SELECT id FROM companies WHERE is_wecom_synced = TRUE AND deleted_at IS NULL`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// LockCompany takes the company row FOR UPDATE inside tx, as GenerateEmployeeNo does. Every transaction that
// inserts an employee takes it first (one of the two), so creations of one company run one after the other. A
// creation with its own number that did not would hold its number in the unique index while its foreign key check
// waits for the company row, and a generating creation holding the row could pick that very number and wait for
// it: a deadlock. Returns pgx.ErrNoRows if the company does not exist.
func LockCompany(ctx context.Context, tx pgx.Tx, companyID int) error {
	var one int
	return tx.QueryRow(ctx, `SELECT 1 FROM companies WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, companyID).Scan(&one)
}

// GenerateEmployeeNo reserves the next employee number for the company. It
// must run inside a transaction, before the employee is inserted: it row-locks
// the company (see LockCompany) so concurrent creations serialize. Numbers
// already used by any employee row (soft-deleted included, as the unique index
// covers them) are skipped. Returns pgx.ErrNoRows if the company does not exist.
func GenerateEmployeeNo(ctx context.Context, tx pgx.Tx, companyID int) (string, error) {
	var prefix string
	var width, next int
	err := tx.QueryRow(ctx, `
		SELECT employee_no_prefix, employee_no_width, employee_no_next
		FROM companies WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, companyID).Scan(&prefix, &width, &next)
	if err != nil {
		return "", err
	}
	no, following, err := NextFreeEmployeeNo(prefix, width, next, func(candidate string) (bool, error) {
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM employees WHERE employee_no = $1`, candidate).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	})
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET employee_no_next = $2, updated_at = NOW() WHERE id = $1`, companyID, following); err != nil {
		return "", err
	}
	return no, nil
}

// ValidateRequest normalizes and validates a save request.
func ValidateRequest(req *SaveCompanyRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.EmployeeNoPrefix = strings.TrimSpace(req.EmployeeNoPrefix)
	if req.Name == "" {
		return ErrNameRequired
	}
	if len([]rune(req.Name)) > maxNameLen {
		return ErrInvalidName
	}
	if len(req.EmployeeNoPrefix) > maxPrefixLen {
		return ErrInvalidPrefix
	}
	for _, r := range req.EmployeeNoPrefix {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return ErrInvalidPrefix
		}
	}
	if req.EmployeeNoWidth < 1 || req.EmployeeNoWidth > maxWidth {
		return ErrInvalidWidth
	}
	if req.EmployeeNoNext < 0 {
		return ErrInvalidNext
	}
	return validateOfferFields(req)
}

// validateOfferFields cleans and checks the optional offer-issuer fields; one that was not sent stays nil.
func validateOfferFields(req *SaveCompanyRequest) error {
	if req.DisplayName != nil {
		v := textkey.Clean(*req.DisplayName)
		if v == "" { // an empty display name means "the same as the legal name"
			v = req.Name
		}
		if utf8.RuneCountInString(v) > maxDisplayNameLen {
			return ErrDisplayNameTooLong
		}
		req.DisplayName = &v
	}
	for _, f := range []struct {
		p   **string
		max int
		err error
	}{
		{&req.HRPhone, maxHRPhoneLen, ErrHRPhoneTooLong},
		{&req.OfferPayrollBank, maxPayrollBankLen, ErrPayrollBankTooLong},
		{&req.OfferInternshipClause, maxInternshipLen, ErrInternshipTooLong},
		{&req.OfferDocuments, maxDocumentsLen, ErrDocumentsTooLong},
	} {
		if *f.p == nil {
			continue
		}
		v := strings.TrimSpace(**f.p)
		if utf8.RuneCountInString(v) > f.max {
			return f.err
		}
		*f.p = &v
	}
	if v := req.OfferValidDays.Value; v != nil && (*v < 1 || *v > maxValidDays) {
		return ErrValidDaysInvalid
	}
	return nil
}
