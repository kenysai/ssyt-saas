-- Organization sync used to be one permission, wecom:sync. Departments and employees are
-- different in reach and risk: a department sync can remove departments from the whole
-- organization, an employee sync only touches people. They are now separate permissions.
--
--   wecom:sync-employees    whoever held wecom:sync (admin, hr)
--   wecom:sync-departments  administrators only
--
-- Grants are copied from the old permission, so nobody gains employee sync and nobody
-- loses it; only the departments half is narrowed to administrators.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('wecom:sync-departments', '企业微信同步部门', 'wecom', 'sync-departments', NULL),
    ('wecom:sync-employees',   '企业微信同步员工', 'wecom', 'sync-employees',   NULL)
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id
FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'wecom:sync'
JOIN permissions np ON np.code = 'wecom:sync-employees'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, np.id
FROM roles r, permissions np
WHERE r.code = 'admin' AND np.code = 'wecom:sync-departments'
ON CONFLICT DO NOTHING;

DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'wecom:sync');
DELETE FROM permissions WHERE code = 'wecom:sync';
