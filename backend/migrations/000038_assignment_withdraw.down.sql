DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'allocation:withdraw');
DELETE FROM permissions WHERE code = 'allocation:withdraw';
ALTER TABLE project_assignments DROP COLUMN IF EXISTS withdrawn_by, DROP COLUMN IF EXISTS withdrawn_reason;
