DROP INDEX IF EXISTS idx_projects_project_manager_id;
ALTER TABLE projects DROP COLUMN IF EXISTS project_manager_id;
