-- 000058: resume intake and AI analysis (recruitment milestone M2).
--
-- The analysis queue is the candidates table itself: a row with analysis_status = 'analyzing' is a job, a worker
-- claims it with a lease (FOR UPDATE SKIP LOCKED), and writes its result back only while the generation it claimed
-- is still the current one. Batch imports get a task row (the parameters the worker needs after a restart) and a
-- row per file, claimed the same way.

-- ---------------------------------------------------------------- candidates
ALTER TABLE candidates
    ADD COLUMN analysis_started_at  TIMESTAMPTZ,                       -- when the status became 'analyzing' (drives "stuck for N min")
    ADD COLUMN analysis_finished_at TIMESTAMPTZ,
    ADD COLUMN analysis_lease_until TIMESTAMPTZ,                       -- worker lease; NULL = not claimed
    ADD COLUMN analysis_attempts    SMALLINT NOT NULL DEFAULT 0,       -- claims since the last enqueue (a crashed run counts)
    ADD COLUMN analysis_generation  INTEGER NOT NULL DEFAULT 0,        -- +1 on every enqueue: a result of an older generation is dropped
    ADD COLUMN analysis_error       VARCHAR(64),                       -- RECRUIT_* code of the last failure
    ADD COLUMN resume_file_name     VARCHAR(255),                      -- sanitised original name, for the download
    ADD COLUMN resume_file_size     BIGINT;

DROP INDEX idx_candidates_analyzing;
CREATE INDEX idx_candidates_analysis_queue ON candidates (analysis_lease_until NULLS FIRST, analysis_started_at)
    WHERE analysis_status = 'analyzing' AND deleted_at IS NULL;

-- ---------------------------------------------------------------- batch import tasks
ALTER TABLE resume_import_tasks
    ADD COLUMN job_id            INTEGER REFERENCES job_vacancies(id) ON DELETE SET NULL,
    ADD COLUMN job_title         VARCHAR(128),                         -- snapshot, for the log and the results
    ADD COLUMN to_pool           BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN reserve_reason    VARCHAR(64),
    ADD COLUMN reserve_direction VARCHAR(32),
    ADD COLUMN operator_name     VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN operator_scope    JSONB NOT NULL DEFAULT '{}',          -- the uploader's owner scope when the task was made (datascope.Owner)
    ADD COLUMN finished_at       TIMESTAMPTZ;
CREATE INDEX idx_resume_import_tasks_operator ON resume_import_tasks (operator_user_id, created_at DESC);

-- one row per uploaded file; the files are stored, so a restart (or another instance) can carry on
CREATE TABLE resume_import_task_files (
    id           SERIAL PRIMARY KEY,
    task_id      VARCHAR(32) NOT NULL REFERENCES resume_import_tasks(task_id) ON DELETE CASCADE,
    seq          INTEGER NOT NULL,                                     -- order inside the task; files are processed in this order
    filename     VARCHAR(255) NOT NULL,                                -- sanitised
    file_key     VARCHAR(255) NOT NULL,                                -- storage key
    file_size    BIGINT NOT NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'success', 'dup', 'failed')),
    candidate_id INTEGER REFERENCES candidates(id) ON DELETE SET NULL,
    lease_until  TIMESTAMPTZ,
    attempts     SMALLINT NOT NULL DEFAULT 0,
    error_code   VARCHAR(64),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, seq)
);
CREATE INDEX idx_import_files_queue ON resume_import_task_files (task_id, seq) WHERE status IN ('pending', 'running');
