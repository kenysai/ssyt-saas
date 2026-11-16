DROP INDEX IF EXISTS uq_companies_one_own;

ALTER TABLE companies DROP COLUMN IF EXISTS is_own;
