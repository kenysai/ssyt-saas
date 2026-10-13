DROP INDEX IF EXISTS uq_companies_one_default;
ALTER TABLE companies DROP CONSTRAINT IF EXISTS chk_companies_default_active;
ALTER TABLE companies
    DROP COLUMN IF EXISTS display_name,
    DROP COLUMN IF EXISTS hr_phone,
    DROP COLUMN IF EXISTS is_active,
    DROP COLUMN IF EXISTS is_default,
    DROP COLUMN IF EXISTS version;
