-- Restore the single permission for everyone who could sync employees (the broader of the two).
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('wecom:sync', '企业微信同步', 'wecom', 'sync', NULL)
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, op.id
FROM role_permissions rp
JOIN permissions sp ON sp.id = rp.permission_id AND sp.code IN ('wecom:sync-employees', 'wecom:sync-departments')
JOIN permissions op ON op.code = 'wecom:sync'
ON CONFLICT DO NOTHING;

DELETE FROM role_permissions WHERE permission_id IN
    (SELECT id FROM permissions WHERE code IN ('wecom:sync-employees', 'wecom:sync-departments'));
DELETE FROM permissions WHERE code IN ('wecom:sync-employees', 'wecom:sync-departments');
