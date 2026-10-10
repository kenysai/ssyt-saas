-- Withdrawing an assignment: it was a mistake and never should have existed. It is removed from the
-- numbers like a deleted row, but the row stays with who withdrew it and why. This is a different act
-- from leaving a project (a real stint that ended), so it has its own permission, which administrators
-- can take away from a role separately.
ALTER TABLE project_assignments
    ADD COLUMN withdrawn_by     VARCHAR(64),
    ADD COLUMN withdrawn_reason TEXT;

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('allocation:withdraw', '撤销误分配', 'allocation', 'withdraw', 'allocation:edit')
ON CONFLICT (code) DO NOTHING;

-- Whoever can edit allocations could already delete an assignment through the API; keep that.
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id
FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'allocation:edit'
JOIN permissions np ON np.code = 'allocation:withdraw'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin' AND p.code = 'allocation:withdraw'
ON CONFLICT DO NOTHING;
