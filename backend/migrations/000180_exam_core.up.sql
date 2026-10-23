-- 000180: the written exam as the public answer link, the server clock and the grading need it.
--   * the link token is stored as its SHA-256 only (like offers since 000120); the plaintext column access_token is
--     dropped. No endpoint has written an exam before this milestone; the guard makes the migration fail clearly
--     instead of losing links if that ever turns out to be wrong.
--   * the clock is the server's: deadline_at is set when the candidate starts (started_at + the limit, or the link's
--     expiry for an exam with no limit); answers are saved as they are typed (save_seq refuses out-of-order saves)
--   * states that make no sense are refused by the database: a link on a draft, a half-set link, a graded exam
--     without a score, a started draft, a counter below zero, a score outside 0..100
-- questions may be '{}' (an older test inserts one): it only has to be an object, the code checks its shape.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM written_exams WHERE access_token IS NOT NULL) THEN
        RAISE EXCEPTION '000180: written_exams has rows with a plaintext link token; resolve them first';
    END IF;
END $$;

ALTER TABLE written_exams DROP COLUMN access_token;            -- its UNIQUE constraint goes with it

ALTER TABLE written_exams
    ADD COLUMN access_token_hash  BYTEA,                        -- sha256(token); the token itself is never stored
    ADD COLUMN job_title          VARCHAR(128),                 -- snapshot: job_id becomes NULL when the vacancy is deleted
    ADD COLUMN deadline_at        TIMESTAMPTZ,                  -- set at the start: started_at + the limit, or token_expiry when unlimited
    ADD COLUMN save_seq           INTEGER NOT NULL DEFAULT 0,   -- number of the last accepted autosave
    ADD COLUMN answers_saved_at   TIMESTAMPTZ,
    ADD COLUMN submit_kind        VARCHAR(16),                  -- candidate / client_timeout / server_timeout
    ADD COLUMN late_seconds       INTEGER NOT NULL DEFAULT 0,   -- how long after the deadline the submission came (server-measured)
    ADD COLUMN objective_score    INTEGER,                      -- choice questions, graded by code at submission
    ADD COLUMN objective_full     INTEGER,
    ADD COLUMN signals            JSONB NOT NULL DEFAULT '{}',  -- integrity signals derived by the server
    ADD COLUMN grader             VARCHAR(16),                  -- llm / typesafe / manual / code
    ADD COLUMN grade_lease_until  TIMESTAMPTZ,                  -- one grading at a time per exam
    ADD COLUMN review             JSONB NOT NULL DEFAULT '{}',  -- HR overrides: {"by","at","questions":{"3":{"got":8,"comment":"..."}},"recommendation"}
    ADD COLUMN graded_by_user_id  VARCHAR(64),
    ADD CONSTRAINT uq_written_exams_token_hash UNIQUE (access_token_hash),
    ADD CONSTRAINT chk_exams_questions_obj CHECK (jsonb_typeof(questions) = 'object'),
    ADD CONSTRAINT chk_exams_answers_obj   CHECK (jsonb_typeof(answers) = 'object' AND octet_length(answers::text) <= 262144),
    ADD CONSTRAINT chk_exams_hash_len      CHECK (access_token_hash IS NULL OR octet_length(access_token_hash) = 32),
    ADD CONSTRAINT chk_exams_token_pair    CHECK ((access_token_hash IS NULL) = (token_expiry IS NULL)),
    ADD CONSTRAINT chk_exams_sent          CHECK (status = 'draft' OR (access_token_hash IS NOT NULL AND sent_at IS NOT NULL)),
    ADD CONSTRAINT chk_exams_started       CHECK (started_at IS NULL OR status <> 'draft'),
    ADD CONSTRAINT chk_exams_deadline      CHECK (deadline_at IS NULL OR started_at IS NOT NULL),
    ADD CONSTRAINT chk_exams_submitted     CHECK (status NOT IN ('submitted', 'graded') OR (submitted_at IS NOT NULL AND started_at IS NOT NULL)),
    ADD CONSTRAINT chk_exams_graded        CHECK (status <> 'graded' OR (graded_at IS NOT NULL AND total_score IS NOT NULL
                                                    AND ai_recommendation IS NOT NULL AND grader IS NOT NULL)),
    ADD CONSTRAINT chk_exams_submit_kind   CHECK (submit_kind IS NULL OR submit_kind IN ('candidate', 'client_timeout', 'server_timeout')),
    ADD CONSTRAINT chk_exams_grader        CHECK (grader IS NULL OR grader IN ('llm', 'typesafe', 'manual', 'code')),
    ADD CONSTRAINT chk_exams_counters      CHECK (switch_count >= 0 AND paste_count >= 0 AND fullscreen_exits >= 0
                                                    AND late_seconds >= 0 AND save_seq >= 0),
    ADD CONSTRAINT chk_exams_score_range   CHECK (total_score IS NULL OR total_score BETWEEN 0 AND 100);

-- the sweeper: exams that are being answered and have a deadline
CREATE INDEX idx_written_exams_deadline ON written_exams (deadline_at) WHERE status = 'sent' AND started_at IS NOT NULL;
