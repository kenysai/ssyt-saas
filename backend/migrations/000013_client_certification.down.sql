-- 删除客户认证表
DROP TABLE IF EXISTS employee_client_certifications;

-- 删除项目认证表的软删除字段
ALTER TABLE employee_project_certifications DROP COLUMN IF EXISTS updated_at;
ALTER TABLE employee_project_certifications DROP COLUMN IF EXISTS deleted_at;

-- 恢复原有的UNIQUE约束
DROP INDEX IF EXISTS idx_project_cert_unique;
ALTER TABLE employee_project_certifications ADD CONSTRAINT employee_project_certifications_employee_id_project_id_level_key UNIQUE(employee_id, project_id, level);