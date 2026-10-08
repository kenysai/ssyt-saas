-- Non-admin test identities. Users: t-none (no permission), t-full (all business perms, scope all),
-- t-dept (employee:view only, data_scope=department), t-dept-empty (same role, no employee => sees nobody).
INSERT INTO roles (code, name, description, is_system, data_scope) VALUES
  ('t_none',  'Test none',  'no permissions', false, 'all'),
  ('t_full',  'Test full',  'all business permissions, scope all', false, 'all'),
  ('t_dept',  'Test dept',  'employee:view, scope department', false, 'department'),
  ('t_sync_emp',  'Test sync employees',  'wecom:sync-employees only (like hr)', false, 'all'),
  ('t_sync_dept', 'Test sync departments', 'wecom:sync-departments only', false, 'all')
ON CONFLICT (code) DO UPDATE SET data_scope = EXCLUDED.data_scope;

DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code IN ('t_none','t_full','t_dept','t_sync_emp','t_sync_dept'));
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 't_full' AND p.code IN (
  'employee:view','employee:create','employee:edit','employee:delete','employee:view-sensitive',
  'project:view','project:create','project:edit','project:delete',
  'allocation:view','allocation:edit','hr:view','hr:edit',
  'config:edit','department:edit','wecom:sync-employees','wecom:sync-departments','wecom:manage');
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_dept' AND p.code = 'employee:view';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_sync_emp' AND p.code = 'wecom:sync-employees';
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_sync_dept' AND p.code = 'wecom:sync-departments';

INSERT INTO users (id, name, status) VALUES
  ('t-none','Test None','active'),('t-full','Test Full','active'),
  ('t-dept','Test Dept','active'),('t-dept-empty','Test Dept Empty','active')
ON CONFLICT (id) DO NOTHING;
INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id FROM (VALUES ('t-none','t_none'),('t-full','t_full'),('t-dept','t_dept'),('t-dept-empty','t_dept')) u(id, code)
JOIN roles r ON r.code = u.code ON CONFLICT DO NOTHING;
