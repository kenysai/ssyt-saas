-- Add data_scope to roles
ALTER TABLE roles ADD COLUMN IF NOT EXISTS data_scope VARCHAR(20) NOT NULL DEFAULT 'all';

-- Seed administration role (may already exist in DB via earlier migration gap)
INSERT INTO roles (code, name, description, menu_codes, is_system, data_scope) VALUES
  ('administration', '行政', 'Administration staff with asset management access',
   ARRAY['menu:dashboard', 'menu:assets'], true, 'all')
ON CONFLICT (code) DO UPDATE SET
  menu_codes = EXCLUDED.menu_codes,
  is_system = EXCLUDED.is_system;

-- Seed asset permissions
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
  ('menu:assets',   '资产管理菜单', 'menu',  'assets', NULL),
  ('asset:view',    '查看资产',     'asset', 'view',   'menu:assets'),
  ('asset:create',  '创建资产',     'asset', 'create', 'asset:view'),
  ('asset:edit',    '编辑资产',     'asset', 'edit',   'asset:view'),
  ('asset:delete',  '删除资产',     'asset', 'delete', 'asset:view')
ON CONFLICT (code) DO NOTHING;

-- Grant asset permissions to administration role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'administration'
  AND p.code IN ('menu:assets', 'asset:view', 'asset:create', 'asset:edit', 'asset:delete')
ON CONFLICT DO NOTHING;

-- Grant asset permissions to admin role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin'
  AND p.code IN ('menu:assets', 'asset:view', 'asset:create', 'asset:edit', 'asset:delete')
ON CONFLICT DO NOTHING;
