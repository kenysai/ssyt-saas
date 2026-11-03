DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code IN ('employee:view-discipline', 'employee:edit-discipline'));
DELETE FROM permissions WHERE code IN ('employee:view-discipline', 'employee:edit-discipline');
DROP TABLE IF EXISTS employee_discipline_attachments;
DROP TABLE IF EXISTS employee_discipline_records;
