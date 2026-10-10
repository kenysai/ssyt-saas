-- Menu access and data access are two settings that never stand in for each other:
--   roles.menu_codes   which sidebar entries a role sees and which pages it can open
--   role_permissions   what it may read or do inside them (plus roles.data_scope for which rows)
-- Menu codes had also been kept as rows in permissions / role_permissions, a second copy that nothing
-- reads any more (the report and dashboard APIs now check report:view / dashboard:view, migration 000039).
-- The sidebar's menus are defined in code (auth/menus.go), which the role editor offers.

-- Old codes: "menu:settings" and "menu:users" were never a sidebar entry; the settings page is
-- "menu:system-settings".
UPDATE roles
SET menu_codes = ARRAY(SELECT DISTINCT unnest(array_replace(array_replace(menu_codes, 'menu:settings', 'menu:system-settings'), 'menu:users', 'menu:system-settings')))
WHERE menu_codes && ARRAY['menu:settings', 'menu:users'];

-- Administrators see every entry.
UPDATE roles SET menu_codes = ARRAY[
    'menu:dashboard', 'menu:departments', 'menu:employees', 'menu:projects', 'menu:allocation',
    'menu:hr', 'menu:assets', 'menu:reports', 'menu:tools', 'menu:system-settings'
] WHERE code = 'admin';

-- The duplicate copy.
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE resource = 'menu');
DELETE FROM permissions WHERE resource = 'menu';
