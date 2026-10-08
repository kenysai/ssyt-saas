-- One-time activation links. A new account has no password: its owner opens the link
-- once and registers a Passkey on their device. Only the SHA-256 of the token is stored,
-- so a database read cannot be turned into a working link.
CREATE TABLE user_invitations (
    id          SERIAL PRIMARY KEY,
    user_id     VARCHAR(100) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  BYTEA NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    revoked_at  TIMESTAMPTZ,
    created_by  VARCHAR(100),               -- admin user id, or 'system' / 'admin-recover'
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_invitations_user_id ON user_invitations(user_id);
