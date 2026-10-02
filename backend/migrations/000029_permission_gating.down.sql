-- Role grants are removed via ON DELETE CASCADE on role_permissions.permission_id
DELETE FROM permissions WHERE code IN ('department:edit', 'config:edit', 'wecom:manage');
