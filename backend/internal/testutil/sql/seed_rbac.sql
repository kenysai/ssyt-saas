-- Non-admin test identities. Users: t-none (no permission), t-full (all business perms, scope all),
-- t-dept (employee:view only, data_scope=department), t-dept-empty (same role, no employee => sees nobody).
-- Recruitment: t-rec-a / t-rec-b (recruit view+edit+offer, recruit scope own), t-rec-view (view only, scope all),
-- t-rec-dept (view+edit, recruit scope department, no employee).
-- Audit: t-audit (audit:view only, so it can read the audit log but nothing else).
INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope) VALUES
  ('t_none',  'Test none',  'no permissions', false, 'all', 'all'),
  ('t_full',  'Test full',  'all business permissions, scope all', false, 'all', 'all'),
  ('t_dept',  'Test dept',  'employee:view, scope department', false, 'department', 'all'),
  ('t_sync_emp',  'Test sync employees',  'wecom:sync-employees only (like hr)', false, 'all', 'all'),
  ('t_sync_dept', 'Test sync departments', 'wecom:sync-departments only', false, 'all', 'all'),
  ('t_rec_own',  'Test recruit own',  'recruit view/edit/offer, own candidates only', false, 'all', 'own'),
  ('t_rec_view', 'Test recruit view', 'recruit:view only, all candidates', false, 'all', 'all'),
  ('t_rec_dept', 'Test recruit dept', 'recruit view/edit, department candidates', false, 'all', 'department'),
  ('t_audit', 'Test audit', 'audit:view only', false, 'all', 'all'),
  ('t_emp_only', 'Test employee create', 'employee view+create only', false, 'all', 'all'),
  ('t_rec_emp', 'Test recruit and employee', 'recruit view+edit, employee view+create (no sensitive)', false, 'all', 'all'),
  ('t_rec_emp_dept', 'Test recruit and employee dept', 'the same, employee scope department', false, 'department', 'all'),
  ('t_rec_own_emp', 'Test recruit own and employee', 'recruit view+edit own candidates, employee view+create', false, 'all', 'own')
ON CONFLICT (code) DO UPDATE SET data_scope = EXCLUDED.data_scope, recruit_data_scope = EXCLUDED.recruit_data_scope;

DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code IN ('t_none','t_full','t_dept','t_sync_emp','t_sync_dept','t_rec_own','t_rec_view','t_rec_dept','t_audit','t_emp_only','t_rec_emp','t_rec_emp_dept','t_rec_own_emp'));
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 't_full' AND p.code IN (
  'employee:view','employee:create','employee:edit','employee:delete','employee:view-sensitive','employee:view-salary','employee:edit-salary','employee:view-discipline','employee:edit-discipline',
  'project:view','project:create','project:edit','project:delete',
  'allocation:view','allocation:edit',
  'recruit:view','recruit:edit','recruit:offer','recruit:manage-jobs','recruit:export','recruit:purge','recruit:archive',
  'recruit:settings','recruit:report','recruit:report-hr',
  'config:edit','department:edit','wecom:sync-employees','wecom:sync-departments','wecom:manage');
-- M5: reading the historical resume library is a permission of its own (t_full holds it like every recruit:* code)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_full' AND p.code = 'recruit:archive-view';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_dept' AND p.code = 'employee:view';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_rec_own' AND p.code IN ('recruit:view','recruit:edit','recruit:offer');
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_rec_view' AND p.code = 'recruit:view';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_rec_dept' AND p.code IN ('recruit:view','recruit:edit');
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_emp_only' AND p.code IN ('employee:view','employee:create');
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code IN ('t_rec_emp','t_rec_emp_dept','t_rec_own_emp') AND p.code IN ('recruit:view','recruit:edit','employee:view','employee:create');
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_audit' AND p.code = 'audit:view';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_sync_emp' AND p.code = 'wecom:sync-employees';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_sync_dept' AND p.code = 'wecom:sync-departments';

INSERT INTO users (id, name, status) VALUES
  ('t-none','Test None','active'),('t-full','Test Full','active'),
  ('t-dept','Test Dept','active'),('t-dept-empty','Test Dept Empty','active'),
  ('t-rec-a','Test Recruit A','active'),('t-rec-b','Test Recruit B','active'),
  ('t-rec-view','Test Recruit View','active'),('t-rec-dept','Test Recruit Dept','active'),
  ('t-audit','Test Audit','active'),
  ('t-emp-only','Test Emp Only','active'),('t-rec-emp','Test Recruit Emp','active'),('t-rec-emp-dept','Test Recruit Emp Dept','active'),
  ('t-rec-own-emp','Test Recruit Own Emp','active')
ON CONFLICT (id) DO NOTHING;
INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id FROM (VALUES ('t-none','t_none'),('t-full','t_full'),('t-dept','t_dept'),('t-dept-empty','t_dept'),
  ('t-rec-a','t_rec_own'),('t-rec-b','t_rec_own'),('t-rec-view','t_rec_view'),('t-rec-dept','t_rec_dept'),('t-audit','t_audit'),
  ('t-emp-only','t_emp_only'),('t-rec-emp','t_rec_emp'),('t-rec-emp-dept','t_rec_emp_dept'),('t-rec-own-emp','t_rec_own_emp')) u(id, code)
JOIN roles r ON r.code = u.code ON CONFLICT DO NOTHING;
