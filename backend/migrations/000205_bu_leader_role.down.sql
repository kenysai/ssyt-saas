-- 000205 down: remove 'bu_leader' role
DELETE FROM user_roles WHERE role_id IN (SELECT id FROM roles WHERE code = 'bu_leader');
DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code = 'bu_leader');
DELETE FROM roles WHERE code = 'bu_leader';
