DROP INDEX IF EXISTS idx_projects_bu_id;

ALTER TABLE projects
    DROP COLUMN IF EXISTS bu_id;
