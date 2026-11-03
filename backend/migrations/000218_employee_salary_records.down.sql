-- The history is dropped; employee_hr_profiles (still there) holds whatever it held before the migration.
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'employee:edit-salary');
DELETE FROM permissions WHERE code = 'employee:edit-salary';
DROP TABLE IF EXISTS employee_salary_records;
