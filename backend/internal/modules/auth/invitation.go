package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// InvitationTTL is how long an activation link works.
const InvitationTTL = 72 * time.Hour

// Who created an invitation, for the audit trail when it is not a signed-in admin.
const (
	InviterSystem       = "system"        // first start of an install with no administrator
	InviterAdminRecover = "admin-recover" // the operator command
)

// ErrInvitationInvalid covers every way a link can be unusable (unknown, expired,
// used, revoked, or its account gone). The caller must not tell them apart: a
// distinct answer for "expired" versus "never existed" lets someone probe tokens.
var ErrInvitationInvalid = errors.New("this activation link is invalid or has expired")

// Invitation is a one-time link that lets the owner of an account register a Passkey.
type Invitation struct {
	ID        int
	UserID    string
	ExpiresAt time.Time
}

// InvitationService creates and redeems activation links. A link is 32 random bytes;
// only its SHA-256 is stored.
type InvitationService struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewInvitationService(pool *pgxpool.Pool) *InvitationService {
	return &InvitationService{pool: pool, now: time.Now}
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Create issues a new link for the user and revokes every earlier unused one, so only
// the most recent link works (resending a link is how a lost one is replaced). The
// plaintext token is returned once and cannot be recovered later.
func (s *InvitationService) Create(ctx context.Context, userID, createdBy string) (token string, expires time.Time, err error) {
	token, err = newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.now()
	expires = now.Add(InvitationTTL)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	defer tx.Rollback(ctx)

	var active bool
	if err := tx.QueryRow(ctx,
		`SELECT status = 'active' FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, userID,
	).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, ErrUserNotFound
		}
		return "", time.Time{}, err
	}
	if !active {
		return "", time.Time{}, ErrInvalidStatus
	}

	if _, err := tx.Exec(ctx,
		`UPDATE user_invitations SET revoked_at = $2 WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL`,
		userID, now); err != nil {
		return "", time.Time{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_invitations (user_id, token_hash, expires_at, created_by, created_at) VALUES ($1, $2, $3, $4, $5)`,
		userID, hashToken(token), expires, createdBy, now); err != nil {
		return "", time.Time{}, err
	}
	// Every link that is issued is on record, whoever issued it: an administrator,
	// the first start of an empty install, or the operator's recovery command.
	if err := writeAudit(ctx, tx, "invitation.created", createdBy, userID, map[string]any{"expires_at": expires}); err != nil {
		return "", time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// Lookup resolves a token to its invitation without using it up. Every failure is
// ErrInvitationInvalid.
func (s *InvitationService) Lookup(ctx context.Context, token string) (*Invitation, error) {
	return s.lookup(ctx, s.pool, token, false)
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *InvitationService) lookup(ctx context.Context, q queryer, token string, lock bool) (*Invitation, error) {
	if token == "" {
		return nil, ErrInvitationInvalid
	}
	want := hashToken(token)
	query := `
		SELECT i.id, i.user_id, i.expires_at, i.token_hash
		FROM user_invitations i JOIN users u ON u.id = i.user_id
		WHERE i.token_hash = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL
		  AND i.expires_at > $2 AND u.deleted_at IS NULL AND u.status = 'active'`
	if lock {
		query += ` FOR UPDATE OF i`
	}
	var inv Invitation
	var stored []byte
	if err := q.QueryRow(ctx, query, want, s.now()).Scan(&inv.ID, &inv.UserID, &inv.ExpiresAt, &stored); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvitationInvalid
		}
		return nil, err
	}
	if subtle.ConstantTimeCompare(stored, want) != 1 {
		return nil, ErrInvitationInvalid
	}
	return &inv, nil
}

// Redeem marks the link used. It succeeds for exactly one caller even if several
// present the same token at once.
func (s *InvitationService) Redeem(ctx context.Context, token string) (*Invitation, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	inv, err := s.lookup(ctx, tx, token, true)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_invitations SET used_at = $2 WHERE id = $1`, inv.ID, s.now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return inv, nil
}

// Release gives a link back after a failed attempt (the person cancelled the prompt, or
// the device refused), so the same link can be tried again. Only a link claimed by
// Redeem and never completed is released; completing it is final.
func (s *InvitationService) Release(ctx context.Context, id int) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE user_invitations SET used_at = NULL WHERE id = $1 AND revoked_at IS NULL`, id)
	return err
}

// RevokeAll cancels every unused link of a user (for example when the account is
// disabled or deleted).
func (s *InvitationService) RevokeAll(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE user_invitations SET revoked_at = $2 WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL`,
		userID, s.now())
	return err
}

// execer is what writeAudit needs; both a pool and a transaction satisfy it.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// writeAudit appends to the authentication audit trail. The same event is also written to the system-wide
// audit_events in the same transaction, so events that happen outside the web server (admin-recover, the first
// administrator) appear in the one audit view too.
func writeAudit(ctx context.Context, q execer, event, actor, targetUserID string, detail map[string]any) error {
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	if _, err = q.Exec(ctx,
		`INSERT INTO auth_audit_log (event, actor, target_user_id, detail) VALUES ($1, $2, $3, $4)`,
		event, actor, targetUserID, raw); err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO audit_events (category, action, outcome, user_id, resource, resource_id, details)
		 VALUES ('security', $1, 'success', $2, 'users', $3, $4::jsonb)`,
		event, actor, targetUserID, raw)
	return err
}
