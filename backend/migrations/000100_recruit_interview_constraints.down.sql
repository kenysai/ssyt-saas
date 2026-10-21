ALTER TABLE interviews
    DROP CONSTRAINT chk_interviews_interviewer,
    DROP CONSTRAINT chk_interviews_token_pair,
    DROP CONSTRAINT chk_interviews_token_strength,
    DROP CONSTRAINT chk_interviews_feedback_needs_token,
    DROP CONSTRAINT chk_interviews_link_scheme;
