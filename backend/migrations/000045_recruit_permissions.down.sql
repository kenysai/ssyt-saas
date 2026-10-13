INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('hr:view', '查看招聘', 'hr', 'view', NULL),
    ('hr:edit', '编辑招聘', 'hr', 'edit', 'hr:view');

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'recruit:view'
JOIN permissions np ON np.code = 'hr:view'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'recruit:edit'
JOIN permissions np ON np.code = 'hr:edit'
ON CONFLICT DO NOTHING;

DELETE FROM roles WHERE code = 'hr_director';
DELETE FROM permissions WHERE resource = 'recruit';
ALTER TABLE roles DROP COLUMN recruit_data_scope;
