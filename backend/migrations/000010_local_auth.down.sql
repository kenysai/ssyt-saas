-- Remove local auth fields
DROP INDEX IF EXISTS idx_users_auth_type;
DROP INDEX IF EXISTS idx_users_username;
ALTER TABLE users DROP COLUMN IF EXISTS username;
ALTER TABLE users DROP COLUMN IF EXISTS auth_type;
ALTER TABLE users DROP COLUMN IF EXISTS password_hash;
