package auth

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Passkey represents a stored WebAuthn credential.
type Passkey struct {
	ID           int        `json:"id"`
	UserID       string     `json:"user_id"`
	CredentialID []byte     `json:"-"`
	PublicKey    []byte     `json:"-"`
	SignCount     uint32     `json:"-"`
	AAGUID       []byte     `json:"-"`
	Name         string     `json:"name"`
	CreatedAt    time.Time  `json:"created_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
}

// PasskeyInfo is the client-facing representation (no key material).
type PasskeyInfo struct {
	ID          int        `json:"id"`
	Name        string     `json:"name"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CredentialID string    `json:"credential_id"` // base64url for display
}

type PasskeyRepository struct {
	pool *pgxpool.Pool
}

func NewPasskeyRepository(pool *pgxpool.Pool) *PasskeyRepository {
	return &PasskeyRepository{pool: pool}
}

func (r *PasskeyRepository) GetByUserID(ctx context.Context, userID string) ([]Passkey, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, user_id, credential_id, public_key, sign_count, aaguid, name, created_at, last_used_at
		 FROM user_passkeys WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var passkeys []Passkey
	for rows.Next() {
		var pk Passkey
		if err := rows.Scan(&pk.ID, &pk.UserID, &pk.CredentialID, &pk.PublicKey,
			&pk.SignCount, &pk.AAGUID, &pk.Name, &pk.CreatedAt, &pk.LastUsedAt); err != nil {
			return nil, err
		}
		passkeys = append(passkeys, pk)
	}
	return passkeys, rows.Err()
}

func (r *PasskeyRepository) GetByCredentialID(ctx context.Context, credID []byte) (*Passkey, error) {
	pk := &Passkey{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, user_id, credential_id, public_key, sign_count, aaguid, name, created_at, last_used_at
		 FROM user_passkeys WHERE credential_id = $1`,
		credID,
	).Scan(&pk.ID, &pk.UserID, &pk.CredentialID, &pk.PublicKey,
		&pk.SignCount, &pk.AAGUID, &pk.Name, &pk.CreatedAt, &pk.LastUsedAt)
	if err != nil {
		return nil, err
	}
	return pk, nil
}

func (r *PasskeyRepository) Save(ctx context.Context, userID string, credID, publicKey, aaguid []byte, signCount uint32, name string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO user_passkeys (user_id, credential_id, public_key, sign_count, aaguid, name)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, credID, publicKey, signCount, aaguid, name,
	)
	return err
}

func (r *PasskeyRepository) UpdateSignCount(ctx context.Context, credID []byte, count uint32) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE user_passkeys SET sign_count = $2, last_used_at = NOW() WHERE credential_id = $1`,
		credID, count,
	)
	return err
}

func (r *PasskeyRepository) Delete(ctx context.Context, id int, userID string) error {
	_, err := r.pool.Exec(ctx,
		`DELETE FROM user_passkeys WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	return err
}

func (r *PasskeyRepository) ToInfoList(passkeys []Passkey) []PasskeyInfo {
	result := make([]PasskeyInfo, len(passkeys))
	for i, pk := range passkeys {
		result[i] = PasskeyInfo{
			ID:           pk.ID,
			Name:         pk.Name,
			CreatedAt:    pk.CreatedAt,
			LastUsedAt:   pk.LastUsedAt,
			CredentialID: base64.RawURLEncoding.EncodeToString(pk.CredentialID),
		}
	}
	return result
}
