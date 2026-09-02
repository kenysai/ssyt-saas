DROP INDEX IF EXISTS idx_users_wecom_user_id;
ALTER TABLE users DROP COLUMN IF EXISTS wecom_user_id;
