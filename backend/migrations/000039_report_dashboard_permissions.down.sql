DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code IN ('dashboard:view', 'report:view'));
DELETE FROM permissions WHERE code IN ('dashboard:view', 'report:view');
