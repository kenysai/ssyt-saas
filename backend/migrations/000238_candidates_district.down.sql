-- 000238 down: the code column, its rule and the nullable text go; the texts the backfill replaced do not come back
-- (see the up file). A row a code had emptied reads '未知' again, which is what "no base city" was before 000238.
ALTER TABLE candidates DROP CONSTRAINT chk_candidates_district_exclusive;
UPDATE candidates SET base_city = '未知' WHERE base_city IS NULL;
ALTER TABLE candidates ALTER COLUMN base_city SET NOT NULL;
ALTER TABLE candidates DROP COLUMN district_code;
