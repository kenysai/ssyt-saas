-- 000207: Line the nine system roles up with what each of them is for.
--
--   manager, bu_leader   lose department:edit and employee:create. Keeping the organization structure and
--                        the employee records is HR's job (and the WeCom sync's); a department or a business
--                        line leads projects, staffs them, reads its own people and changes their project
--                        details - it does not create or delete departments, nor create people.
--   finance              gains menu:projects + project:view. Reconciling client billing and project cost needs
--                        the client list, the project pages and their contract attachments; it stays read-only
--                        (no project:create/edit/delete) and keeps its employee access (employee:view only).
--   hr                   gains menu:departments (the structure it hires into and reads the headcount of),
--                        recruit:export and recruit:archive-view (looking a candidate up in the historical
--                        library before sourcing again).
--   hr_director          gains menu:departments, department:edit and wecom:sync-departments (the organization
--                        is its to keep), plus the rest of the recruitment permissions it was missing
--                        (recruit:export, recruit:purge, recruit:archive, recruit:archive-view,
--                        recruit:settings): it owns recruiting, so the library, the settings and the export
--                        are its as much as the candidate list.

-- 1. A department lead does not create or delete departments, nor create people.
DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code IN ('manager', 'bu_leader'))
  AND permission_id IN (SELECT id FROM permissions WHERE code IN ('department:edit', 'employee:create'));

-- 2. Menus (one row per role; the sidebar orders them itself, so the appended ones land in their group).
UPDATE roles SET menu_codes = array_append(menu_codes, 'menu:projects')
WHERE code = 'finance' AND NOT ('menu:projects' = ANY (menu_codes));

UPDATE roles SET menu_codes = array_append(menu_codes, 'menu:departments')
WHERE code IN ('hr', 'hr_director') AND NOT ('menu:departments' = ANY (menu_codes));

-- 3. Data permissions.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'finance' AND p.code = 'project:view'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'hr' AND p.code IN ('recruit:export', 'recruit:archive-view')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'hr_director'
  AND p.code IN ('department:edit', 'wecom:sync-departments',
                 'recruit:export', 'recruit:purge', 'recruit:archive', 'recruit:archive-view', 'recruit:settings')
ON CONFLICT DO NOTHING;
