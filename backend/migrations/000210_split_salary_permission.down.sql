-- Back to the single permission 000209 left behind: hr without the pay.
--
-- Note: rolling forward again re-derives employee:view-salary from the roles that hold employee:view-sensitive, so a
-- role that had been granted only the pay (through the UI, after this migration) has to be granted it again.

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'hr')
  AND permission_id IN (SELECT id FROM permissions WHERE code = 'employee:view-sensitive');

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'employee:view-salary');

DELETE FROM permissions WHERE code = 'employee:view-salary';
