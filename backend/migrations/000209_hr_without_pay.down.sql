-- Back to the recruiter who reads the pay: 000029 gave hr employee:view-sensitive along with the rest of the
-- employee permissions.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'hr' AND p.code = 'employee:view-sensitive'
ON CONFLICT DO NOTHING;
