-- Best effort: put the menu rows back as permissions and grant them to roles that show the menu.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('menu:dashboard',       '仪表盘菜单',   'menu', 'dashboard',       NULL),
    ('menu:departments',     '部门管理菜单', 'menu', 'departments',     NULL),
    ('menu:employees',       '员工管理菜单', 'menu', 'employees',       NULL),
    ('menu:projects',        '项目管理菜单', 'menu', 'projects',        NULL),
    ('menu:allocation',      '人员分配菜单', 'menu', 'allocation',      NULL),
    ('menu:hr',              '招聘管理菜单', 'menu', 'hr',              NULL),
    ('menu:assets',          '资产管理菜单', 'menu', 'assets',          NULL),
    ('menu:reports',         '数据报表菜单', 'menu', 'reports',         NULL),
    ('menu:tools',           '工具箱菜单',   'menu', 'tools',           NULL),
    ('menu:system-settings', '系统设置菜单', 'menu', 'system-settings', NULL)
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.resource = 'menu' AND p.code = ANY(r.menu_codes)
ON CONFLICT DO NOTHING;
