DROP INDEX IF EXISTS idx_interviewers_feedback_token;

ALTER TABLE interviewers DROP COLUMN IF EXISTS feedback_submitted_at;
ALTER TABLE interviewers DROP COLUMN IF EXISTS feedback_token_expiry;
ALTER TABLE interviewers DROP COLUMN IF EXISTS feedback_token;
