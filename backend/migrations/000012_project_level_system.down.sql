-- Remove level system fields from projects table
ALTER TABLE projects DROP COLUMN IF EXISTS level_system_name;
ALTER TABLE projects DROP COLUMN IF EXISTS level_values;
ALTER TABLE projects DROP COLUMN IF EXISTS level_labels;
ALTER TABLE projects DROP COLUMN IF EXISTS cert_levels;

-- Remove project_level from project_assignments
ALTER TABLE project_assignments DROP COLUMN IF EXISTS project_level;

-- Drop employee_project_certifications table
DROP TABLE IF EXISTS employee_project_certifications;