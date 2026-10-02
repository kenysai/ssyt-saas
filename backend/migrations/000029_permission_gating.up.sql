-- Permission codes for gating write operations that previously had no
-- permission check beyond authentication.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('department:edit', '编辑部门', 'department', 'edit', 'menu:departments'),
    ('config:edit', '编辑系统配置', 'config', 'edit', 'menu:settings'),
    ('wecom:manage', '企业微信管理', 'wecom', 'manage', NULL)
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code IN ('admin', 'manager') AND p.code = 'department:edit'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin' AND p.code = 'config:edit'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code IN ('admin', 'hr') AND p.code = 'wecom:manage'
ON CONFLICT DO NOTHING;
