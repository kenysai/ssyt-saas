DROP TABLE resume_import_task_files;

DROP INDEX idx_resume_import_tasks_operator;
ALTER TABLE resume_import_tasks
    DROP COLUMN finished_at,
    DROP COLUMN operator_scope,
    DROP COLUMN operator_name,
    DROP COLUMN reserve_direction,
    DROP COLUMN reserve_reason,
    DROP COLUMN to_pool,
    DROP COLUMN job_title,
    DROP COLUMN job_id;

DROP INDEX idx_candidates_analysis_queue;
CREATE INDEX idx_candidates_analyzing ON candidates (created_at) WHERE analysis_status = 'analyzing';
ALTER TABLE candidates
    DROP COLUMN resume_file_size,
    DROP COLUMN resume_file_name,
    DROP COLUMN analysis_error,
    DROP COLUMN analysis_generation,
    DROP COLUMN analysis_attempts,
    DROP COLUMN analysis_lease_until,
    DROP COLUMN analysis_finished_at,
    DROP COLUMN analysis_started_at;
