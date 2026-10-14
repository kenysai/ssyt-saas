-- 000046: deleting a vacancy must not fail on the records that only remember it. An interview or a written exam
-- keeps its candidate; its job_id is a reference to the vacancy it was for, so it becomes NULL with the
-- vacancy. candidates.job_id stays RESTRICT on purpose: the service detaches the bin's candidates itself, in
-- the same transaction, and refuses while live pipeline candidates hang on the vacancy.
ALTER TABLE interviews DROP CONSTRAINT interviews_job_id_fkey;
ALTER TABLE interviews ADD CONSTRAINT interviews_job_id_fkey
    FOREIGN KEY (job_id) REFERENCES job_vacancies(id) ON DELETE SET NULL;

ALTER TABLE written_exams DROP CONSTRAINT written_exams_job_id_fkey;
ALTER TABLE written_exams ADD CONSTRAINT written_exams_job_id_fkey
    FOREIGN KEY (job_id) REFERENCES job_vacancies(id) ON DELETE SET NULL;
