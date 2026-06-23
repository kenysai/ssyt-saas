-- Add level system fields to projects table
ALTER TABLE projects ADD COLUMN level_system_name VARCHAR(50);
ALTER TABLE projects ADD COLUMN level_values TEXT[];
ALTER TABLE projects ADD COLUMN level_labels JSONB;
ALTER TABLE projects ADD COLUMN cert_levels TEXT[];

-- Add project_level field to project_assignments
ALTER TABLE project_assignments ADD COLUMN project_level VARCHAR(20);

-- Create employee_project_certifications table for certification history
CREATE TABLE employee_project_certifications (
  id SERIAL PRIMARY KEY,
  employee_id INT NOT NULL REFERENCES employees(id),
  project_id INT NOT NULL REFERENCES projects(id),
  level VARCHAR(20) NOT NULL,
  certified_at DATE NOT NULL,
  notes TEXT,
  created_at TIMESTAMP DEFAULT NOW(),

  UNIQUE(employee_id, project_id, level)
);

CREATE INDEX idx_cert_emp_project ON employee_project_certifications(employee_id, project_id);
CREATE INDEX idx_cert_project_level ON employee_project_certifications(project_id, level);

-- Add comments
COMMENT ON COLUMN projects.level_system_name IS '等级体系名称，如"W系列"、"L系列"';
COMMENT ON COLUMN projects.level_values IS '项目等级值列表，如["W1","W2","W3","W4","W5"]';
COMMENT ON COLUMN projects.level_labels IS '等级中文别名，如{"W1":"初级","W3":"中级"}';
COMMENT ON COLUMN projects.cert_levels IS '认证等级列表，如["L1","L2","L3"]';
COMMENT ON COLUMN project_assignments.project_level IS '员工在该项目的等级';
COMMENT ON TABLE employee_project_certifications IS '员工项目认证历史记录';