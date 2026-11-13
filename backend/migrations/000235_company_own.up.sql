-- 000235: a company may be marked as ours. The dashboard counts the people of that one company beside the whole
-- roster, so "how many of these people are ours" is answerable from a figure rather than from a list the reader has
-- to count by hand. The marker replaces what the name of the legal entity used to imply: the environment the
-- employees of 江苏盛世云图数字科技有限公司 belong to is the one that names itself here, and the name is what the
-- backfill below has to go on (at most one live company wears the marker, enforced by uq_companies_one_own).
ALTER TABLE companies ADD COLUMN is_own BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE companies SET is_own = TRUE, updated_at = NOW()
WHERE id = (SELECT id FROM companies WHERE deleted_at IS NULL AND name LIKE '%云图%' ORDER BY id LIMIT 1);

CREATE UNIQUE INDEX uq_companies_one_own ON companies (is_own) WHERE is_own AND deleted_at IS NULL;
