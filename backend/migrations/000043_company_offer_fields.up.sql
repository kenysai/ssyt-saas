-- 000043: companies become the issuer of recruitment offers: a public display name, an HR contact phone,
-- enabled / default flags and an optimistic-lock version. `name` stays the legal name.

ALTER TABLE companies
    ADD COLUMN display_name VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN hr_phone     VARCHAR(32)  NOT NULL DEFAULT '',
    ADD COLUMN is_active    BOOLEAN      NOT NULL DEFAULT TRUE,
    ADD COLUMN is_default   BOOLEAN      NOT NULL DEFAULT FALSE,
    ADD COLUMN version      INTEGER      NOT NULL DEFAULT 1;

-- An empty display_name means "same as the legal name" (the service writes it, reads fall back to it).
UPDATE companies SET display_name = name;

ALTER TABLE companies
    ADD CONSTRAINT chk_companies_default_active CHECK (NOT is_default OR is_active);

-- at most one non-deleted company is the default issuer
CREATE UNIQUE INDEX uq_companies_one_default ON companies (is_default) WHERE is_default AND deleted_at IS NULL;

-- the company the employees are synced into is the initial default
UPDATE companies SET is_default = TRUE WHERE id = (
    SELECT id FROM companies WHERE deleted_at IS NULL ORDER BY is_wecom_synced DESC, id LIMIT 1);
