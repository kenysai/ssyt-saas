ALTER TABLE users ADD COLUMN IF NOT EXISTS wecom_user_id VARCHAR(64) UNIQUE;
CREATE INDEX IF NOT EXISTS idx_users_wecom_user_id ON users(wecom_user_id);
