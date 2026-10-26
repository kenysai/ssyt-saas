-- 000205: Split department management roles into department manager ('manager', no salary access)
-- and business line leader ('bu_leader', read-only salary access within their department subtree).

-- 1. Ensure 'manager' uses department data_scope and does NOT hold employee:view-sensitive
UPDATE roles
SET data_scope = 'department'
WHERE code = 'manager';

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'manager')
  AND permission_id IN (SELECT id FROM permissions WHERE code = 'employee:view-sensitive');

-- 2. Create system role 'bu_leader' (业务线负责人) with department data_scope
INSERT INTO roles (code, name, description, menu_codes, is_system, data_scope, recruit_data_scope)
SELECT
    'bu_leader',
    '业务线负责人',
    '业务线负责人，可管理所辖业务线部门、员工、项目与分配，并可查看本业务线员工薪资',
    r.menu_codes,
    true,
    'department',
    'all'
FROM roles r
WHERE r.code = 'manager'
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    menu_codes = EXCLUDED.menu_codes,
    is_system = true,
    data_scope = 'department',
    recruit_data_scope = 'all';

-- 3. Grant 'bu_leader' all permissions of 'manager' plus 'employee:view-sensitive'
INSERT INTO role_permissions (role_id, permission_id)
SELECT b.id, rp.permission_id
FROM roles b
JOIN roles m ON m.code = 'manager'
JOIN role_permissions rp ON rp.role_id = m.id
WHERE b.code = 'bu_leader'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'bu_leader'
  AND p.code = 'employee:view-sensitive'
ON CONFLICT DO NOTHING;
