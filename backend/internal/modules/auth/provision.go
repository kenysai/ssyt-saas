package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Provisioner handles the two situations where there is nobody signed in who could
// issue an activation link: a brand new install with no administrator, and an install
// whose administrators can no longer sign in. Neither creates a password; both end in an
// ordinary one-time activation link, so there is one mechanism to secure and to test.
type Provisioner struct {
	pool        *pgxpool.Pool
	invitations *InvitationService
}

func NewProvisioner(pool *pgxpool.Pool, inv *InvitationService) *Provisioner {
	return &Provisioner{pool: pool, invitations: inv}
}

// FirstAdminLockKey is the Postgres advisory lock that serializes the first-admin step
// across instances that start at the same time (an arbitrary constant; it only has to be
// the same everywhere). Exported so a test can hold it and see the step wait.
const FirstAdminLockKey int64 = 0x44475441444d494e // "DGTADMIN"

// ErrNoSuchUser is returned by the recovery command for an unknown or inactive account.
var ErrNoSuchUser = errors.New("no active account with that username")

// EnsureFirstAdmin makes sure an install with no active administrator can get one. When
// there is none it creates (or reuses) a passwordless account with the admin role and
// issues it an activation link, returned for the caller to print. When an administrator
// already exists it does nothing, so a normal deployment never creates an account.
//
// created is false when nothing was needed. The account is reused on every start until
// somebody activates it, so repeated restarts do not pile up accounts.
func (p *Provisioner) EnsureFirstAdmin(ctx context.Context, username string) (userID, token string, created bool, err error) {
	username = strings.TrimSpace(username)
	if username == "" {
		username = "admin"
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", "", false, err
	}
	defer tx.Rollback(ctx)

	// Two instances starting together must not both create an administrator.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, FirstAdminLockKey); err != nil {
		return "", "", false, err
	}

	// An administrator counts only if somebody can actually sign in as them. The account
	// this step made on an earlier start has no Passkey, password or WeCom binding yet,
	// so it does not count; otherwise a link that expired before use could never be
	// replaced on a fresh install.
	var admins int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM users u
		JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id
		WHERE r.code = 'admin' AND u.status = 'active' AND u.deleted_at IS NULL
		  AND (   EXISTS (SELECT 1 FROM user_passkeys p WHERE p.user_id = u.id)
		       OR COALESCE(u.password_hash, '') <> ''
		       OR COALESCE(u.wecom_user_id, '') <> '')`).Scan(&admins); err != nil {
		return "", "", false, err
	}
	if admins > 0 {
		return "", "", false, nil
	}

	// No administrator. Reuse the account an earlier start made, if it is still there.
	userID = "local_" + username
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists); err != nil {
		return "", "", false, err
	}
	if !exists {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, name, status, auth_type, username, created_at, updated_at)
			VALUES ($1, $2, 'active', 'local', $3, NOW(), NOW())`, userID, "管理员 "+username, username); err != nil {
			return "", "", false, fmt.Errorf("create the first administrator: %w", err)
		}
	} else if _, err := tx.Exec(ctx, `UPDATE users SET status = 'active', deleted_at = NULL WHERE id = $1`, userID); err != nil {
		return "", "", false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, assigned_at)
		SELECT $1, id, NOW() FROM roles WHERE code = 'admin'
		ON CONFLICT DO NOTHING`, userID); err != nil {
		return "", "", false, fmt.Errorf("assign the admin role: %w", err)
	}
	if err := writeAudit(ctx, tx, "first_admin.created", InviterSystem, userID, map[string]any{"username": username}); err != nil {
		return "", "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", false, err
	}

	token, _, err = p.invitations.Create(ctx, userID, InviterSystem)
	if err != nil {
		return "", "", false, err
	}
	return userID, token, true, nil
}

// Recover issues a fresh activation link for an active account, for the operator who
// can run commands on the server. With revokePasskeys it first removes the account's
// registered Passkeys (the device was lost or may be compromised); without it the new
// link only adds another device. It never sets a password and never bypasses the
// activation ceremony, and it is recorded in the audit trail.
func (p *Provisioner) Recover(ctx context.Context, username string, revokePasskeys bool) (userID, token string, removed int64, err error) {
	username = strings.TrimSpace(username)
	if err := p.pool.QueryRow(ctx,
		`SELECT id FROM users WHERE username = $1 AND status = 'active' AND deleted_at IS NULL`, username,
	).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", 0, ErrNoSuchUser
		}
		return "", "", 0, err
	}

	if revokePasskeys {
		tag, err := p.pool.Exec(ctx, `DELETE FROM user_passkeys WHERE user_id = $1`, userID)
		if err != nil {
			return "", "", 0, err
		}
		removed = tag.RowsAffected()
		if err := writeAudit(ctx, p.pool, "passkeys.revoked", InviterAdminRecover, userID, map[string]any{"removed": removed}); err != nil {
			return "", "", 0, err
		}
	}

	token, _, err = p.invitations.Create(ctx, userID, InviterAdminRecover)
	if err != nil {
		return "", "", 0, err
	}
	return userID, token, removed, nil
}
