-- Phase 4 of rims-bodao AI recruitment migration: interviewer feedback via a
-- public token link (no login required). Unlike rims-bodao (which models a
-- single interviewer name per interview), DGT already normalizes interviewers
-- into their own `interviewers` table (interview_id + employee_id), so each
-- interviewer on a panel gets their own feedback link/token rather than one
-- link per interview.

ALTER TABLE interviewers ADD COLUMN feedback_token VARCHAR(64) UNIQUE;
ALTER TABLE interviewers ADD COLUMN feedback_token_expiry TIMESTAMP;
ALTER TABLE interviewers ADD COLUMN feedback_submitted_at TIMESTAMP;

CREATE INDEX idx_interviewers_feedback_token ON interviewers(feedback_token);

COMMENT ON COLUMN interviewers.feedback_token IS '面试官免登录反馈链接 token（/api/public/interview-feedback/:token）';
COMMENT ON COLUMN interviewers.feedback_token_expiry IS 'token 过期时间，生成时设为 7 天后';
COMMENT ON COLUMN interviewers.feedback_submitted_at IS '面试官通过链接提交反馈的时间，非空表示已提交，不可重复提交';
