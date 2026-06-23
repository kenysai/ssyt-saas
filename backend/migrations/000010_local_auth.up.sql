-- Add password fields to users table for local authentication
ALTER TABLE users ADD COLUMN IF NOT EXISTS password_hash VARCHAR(255);
ALTER TABLE users ADD COLUMN IF NOT EXISTS auth_type VARCHAR(20) NOT NULL DEFAULT 'wework';
ALTER TABLE users ADD COLUMN IF NOT EXISTS username VARCHAR(100) UNIQUE;

-- Create index on username for login lookup
CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);
CREATE INDEX IF NOT EXISTS idx_users_auth_type ON users(auth_type);

-- Add comment
COMMENT ON COLUMN users.password_hash IS 'bcrypt password hash for local auth';
COMMENT ON COLUMN users.auth_type IS 'Authentication type: local or wework';
COMMENT ON COLUMN users.username IS 'Username for local authentication';
