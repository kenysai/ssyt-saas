DROP INDEX IF EXISTS idx_departments_kind;

ALTER TABLE departments DROP COLUMN IF EXISTS kind;
