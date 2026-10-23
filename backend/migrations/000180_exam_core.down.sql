DROP INDEX IF EXISTS idx_written_exams_deadline;

ALTER TABLE written_exams
    DROP CONSTRAINT IF EXISTS chk_exams_score_range,
    DROP CONSTRAINT IF EXISTS chk_exams_counters,
    DROP CONSTRAINT IF EXISTS chk_exams_grader,
    DROP CONSTRAINT IF EXISTS chk_exams_submit_kind,
    DROP CONSTRAINT IF EXISTS chk_exams_graded,
    DROP CONSTRAINT IF EXISTS chk_exams_submitted,
    DROP CONSTRAINT IF EXISTS chk_exams_deadline,
    DROP CONSTRAINT IF EXISTS chk_exams_started,
    DROP CONSTRAINT IF EXISTS chk_exams_sent,
    DROP CONSTRAINT IF EXISTS chk_exams_token_pair,
    DROP CONSTRAINT IF EXISTS chk_exams_hash_len,
    DROP CONSTRAINT IF EXISTS chk_exams_answers_obj,
    DROP CONSTRAINT IF EXISTS chk_exams_questions_obj,
    DROP CONSTRAINT IF EXISTS uq_written_exams_token_hash,
    DROP COLUMN IF EXISTS graded_by_user_id,
    DROP COLUMN IF EXISTS review,
    DROP COLUMN IF EXISTS grade_lease_until,
    DROP COLUMN IF EXISTS grader,
    DROP COLUMN IF EXISTS signals,
    DROP COLUMN IF EXISTS objective_full,
    DROP COLUMN IF EXISTS objective_score,
    DROP COLUMN IF EXISTS late_seconds,
    DROP COLUMN IF EXISTS submit_kind,
    DROP COLUMN IF EXISTS answers_saved_at,
    DROP COLUMN IF EXISTS save_seq,
    DROP COLUMN IF EXISTS deadline_at,
    DROP COLUMN IF EXISTS job_title,
    DROP COLUMN IF EXISTS access_token_hash;

-- the plaintext links are gone for good: the column comes back empty
ALTER TABLE written_exams ADD COLUMN access_token VARCHAR(64) UNIQUE;
