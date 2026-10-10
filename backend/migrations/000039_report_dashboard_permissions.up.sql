-- The report and dashboard APIs used to check "menu:reports" / "menu:dashboard" among a role's permissions.
-- That is a menu code: it says which entry shows, not what data may be read, and it lived in a second place
-- from the menu list itself (roles.menu_codes), so a role could show the menu and still get a 403 (the finance
-- role did), or the other way round. They now check real data permissions.
--
--   dashboard:view   the dashboard and the monthly trend
--   report:view      the five reports, their export and download, and the monthly trend
--
-- Everyone who could open a page before can still open it: a role is granted the new permission when it holds
-- the menu in either place.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('dashboard:view', '查看仪表盘', 'dashboard', 'view', NULL),
    ('report:view',    '查看报表',   'report',    'view', NULL)
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r JOIN permissions p ON p.code = 'dashboard:view'
WHERE 'menu:dashboard' = ANY(r.menu_codes)
   OR EXISTS (SELECT 1 FROM role_permissions rp JOIN permissions mp ON mp.id = rp.permission_id
              WHERE rp.role_id = r.id AND mp.code = 'menu:dashboard')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r JOIN permissions p ON p.code = 'report:view'
WHERE 'menu:reports' = ANY(r.menu_codes)
   OR EXISTS (SELECT 1 FROM role_permissions rp JOIN permissions mp ON mp.id = rp.permission_id
              WHERE rp.role_id = r.id AND mp.code = 'menu:reports')
ON CONFLICT DO NOTHING;

-- administrators hold everything
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin' AND p.code IN ('dashboard:view', 'report:view')
ON CONFLICT DO NOTHING;
