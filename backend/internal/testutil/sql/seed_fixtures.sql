-- Deterministic org fixtures for E2E (applied by scripts/test-db.sh seed after reset + seed_rbac).
INSERT INTO departments (name, parent_id, kind) VALUES ('公司总部', NULL, 'bu'); -- 1
INSERT INTO departments (name, parent_id) VALUES ('研发中心', 1), ('产品中心', 1); -- 2,3
INSERT INTO departments (name, parent_id) VALUES ('平台组', 2);                 -- 4

INSERT INTO position_configs (name, category, sort_order) VALUES ('测试岗位', 'tech', 99) ON CONFLICT (name) DO NOTHING;

INSERT INTO employees (name, employee_no, status, position, company_id, hire_date) VALUES
  ('张三','SS00001','active','开发工程师',(SELECT id FROM companies WHERE name='我司'),'2024-01-01'),
  ('李四','SS00002','active','产品经理',  (SELECT id FROM companies WHERE name='我司'),'2024-01-01'),
  ('王五','SS00003','active','开发工程师',(SELECT id FROM companies WHERE name='我司'),'2024-01-01');
INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES (1,2,TRUE),(2,3,TRUE),(3,4,TRUE);
INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source) VALUES (1,2,TRUE,'2024-01-01','baseline'),(2,3,TRUE,'2024-01-01','baseline'),(3,4,TRUE,'2024-01-01','baseline');
UPDATE companies SET employee_no_next = 4 WHERE name='我司';
UPDATE users SET employee_id = 1 WHERE id = 't-dept';

INSERT INTO clients (name, short_name, status) VALUES ('示例客户','示例','active');
INSERT INTO projects (client_id, name, code, status, owner_id, start_date, bu_id) VALUES (1,'示例项目','P-E2E-001','active',1,'2024-01-01',1); -- bu_id 1 = 公司总部
