-- 000207 down: take back what 000207 handed out and restore the two grants it removed.

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'finance')
  AND permission_id IN (SELECT id FROM permissions WHERE code = 'project:view');

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'hr')
  AND permission_id IN (SELECT id FROM permissions WHERE code IN ('recruit:export', 'recruit:archive-view'));

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'hr_director')
  AND permission_id IN (SELECT id FROM permissions WHERE code IN ('department:edit', 'wecom:sync-departments',
                                                                 'recruit:export', 'recruit:purge', 'recruit:archive',
                                                                 'recruit:archive-view', 'recruit:settings'));

UPDATE roles SET menu_codes = array_remove(menu_codes, 'menu:projects') WHERE code = 'finance';
UPDATE roles SET menu_codes = array_remove(menu_codes, 'menu:departments') WHERE code IN ('hr', 'hr_director');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code IN ('manager', 'bu_leader') AND p.code IN ('department:edit', 'employee:create')
ON CONFLICT DO NOTHING;
