-- M3 reserves migration numbers 000100-000119 (M2 uses the numbers after 000057, M4 uses 000120-000139).
-- The recruitment tables are empty in production when this runs, so the checks cannot reject existing rows.
ALTER TABLE interviews
    ADD CONSTRAINT chk_interviews_interviewer CHECK (btrim(interviewer_name) <> ''),
    ADD CONSTRAINT chk_interviews_token_pair CHECK ((feedback_token IS NULL) = (feedback_token_expiry IS NULL)),
    ADD CONSTRAINT chk_interviews_token_strength CHECK (feedback_token IS NULL OR length(feedback_token) >= 43),
    ADD CONSTRAINT chk_interviews_feedback_needs_token CHECK (feedback_submitted_at IS NULL OR feedback_token IS NOT NULL),
    ADD CONSTRAINT chk_interviews_link_scheme CHECK (meeting_link IS NULL OR meeting_link ~* '^https?://');
