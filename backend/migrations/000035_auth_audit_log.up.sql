-- Who issued an activation link, who recovered an account, when. Rows keep the target's
-- id as plain text (no foreign key) so the trail survives the account being deleted.
CREATE TABLE auth_audit_log (
    id             SERIAL PRIMARY KEY,
    event          VARCHAR(50) NOT NULL,        -- invitation.created, passkeys.revoked, first_admin.created
    actor          VARCHAR(100) NOT NULL,       -- admin user id, 'system' or 'admin-recover'
    target_user_id VARCHAR(100),
    detail         JSONB,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_auth_audit_log_target ON auth_audit_log(target_user_id);
CREATE INDEX idx_auth_audit_log_created_at ON auth_audit_log(created_at);
