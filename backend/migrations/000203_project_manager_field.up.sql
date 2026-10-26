-- 000203: add project_manager_id to projects so a project can record both its owner (负责人) and its project manager (项目经理).
ALTER TABLE projects
    ADD COLUMN IF NOT EXISTS project_manager_id INTEGER REFERENCES employees(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_projects_project_manager_id ON projects (project_manager_id) WHERE deleted_at IS NULL;
