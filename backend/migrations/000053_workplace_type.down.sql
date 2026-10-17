-- 000053: back to name + alias + sort_order. The merged names stay names (the alias column comes back empty) and the
-- type is dropped.
DROP INDEX idx_workplaces_company_name_unique;
ALTER TABLE workplaces
    DROP CONSTRAINT chk_workplaces_type,
    DROP COLUMN type,
    ADD COLUMN alias VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX idx_workplaces_company_name_unique
    ON workplaces (company_id, lower(name)) WHERE deleted_at IS NULL;
