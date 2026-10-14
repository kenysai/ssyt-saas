ALTER TABLE written_exams DROP CONSTRAINT written_exams_job_id_fkey;
ALTER TABLE written_exams ADD CONSTRAINT written_exams_job_id_fkey
    FOREIGN KEY (job_id) REFERENCES job_vacancies(id) ON DELETE RESTRICT;

ALTER TABLE interviews DROP CONSTRAINT interviews_job_id_fkey;
ALTER TABLE interviews ADD CONSTRAINT interviews_job_id_fkey
    FOREIGN KEY (job_id) REFERENCES job_vacancies(id) ON DELETE RESTRICT;
