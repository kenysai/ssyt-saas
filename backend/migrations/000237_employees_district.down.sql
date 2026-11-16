-- 000237 down: the code column and its rule go; the texts the backfill replaced do not come back (see the up file).
ALTER TABLE employees DROP CONSTRAINT chk_employees_district_exclusive;
ALTER TABLE employees DROP COLUMN district_code;
