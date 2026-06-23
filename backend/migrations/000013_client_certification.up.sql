-- 创建客户认证表
CREATE TABLE employee_client_certifications (
  id SERIAL PRIMARY KEY,
  employee_id INT NOT NULL REFERENCES employees(id),
  client_id INT NOT NULL REFERENCES clients(id),
  level VARCHAR(20) NOT NULL,
  certified_at DATE NOT NULL,
  notes TEXT,
  created_at TIMESTAMP DEFAULT NOW(),
  updated_at TIMESTAMP DEFAULT NOW(),
  deleted_at TIMESTAMP,
  UNIQUE(employee_id, client_id, level)
);

-- 创建索引
CREATE INDEX idx_client_cert_emp_client ON employee_client_certifications(employee_id, client_id);
CREATE INDEX idx_client_cert_client_level ON employee_client_certifications(client_id, level);

-- 为项目认证表添加软删除字段
ALTER TABLE employee_project_certifications ADD COLUMN updated_at TIMESTAMP DEFAULT NOW();
ALTER TABLE employee_project_certifications ADD COLUMN deleted_at TIMESTAMP;

-- 更新项目认证的UNIQUE约束（考虑软删除）
ALTER TABLE employee_project_certifications DROP CONSTRAINT IF EXISTS employee_project_certifications_employee_id_project_id_level_key;
CREATE UNIQUE INDEX idx_project_cert_unique ON employee_project_certifications(employee_id, project_id, level) WHERE deleted_at IS NULL;