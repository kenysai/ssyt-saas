CREATE TABLE user_passkeys (
    id            SERIAL PRIMARY KEY,
    user_id       VARCHAR(100) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id BYTEA NOT NULL UNIQUE,
    public_key    BYTEA NOT NULL,
    sign_count    BIGINT NOT NULL DEFAULT 0,
    aaguid        BYTEA,
    name          VARCHAR(100) NOT NULL DEFAULT 'My Passkey',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at  TIMESTAMPTZ
);

CREATE INDEX idx_user_passkeys_user_id ON user_passkeys(user_id);
