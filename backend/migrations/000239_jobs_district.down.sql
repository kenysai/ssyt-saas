-- 000239 down: the code column, its rule and the nullable text go; the texts the backfill replaced do not come back
-- (see the up file). A row a code had emptied reads '' again, which is what "no base location" was before 000239.
ALTER TABLE job_vacancies DROP CONSTRAINT chk_job_vacancies_district_exclusive;
UPDATE job_vacancies SET base_location = '' WHERE base_location IS NULL;
ALTER TABLE job_vacancies ALTER COLUMN base_location SET NOT NULL;
ALTER TABLE job_vacancies DROP COLUMN district_code;
