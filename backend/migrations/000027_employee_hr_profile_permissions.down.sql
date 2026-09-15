DROP TABLE IF EXISTS employee_hr_profiles;

-- Remove role grants (cascade via FK) and the permission seeds
DELETE FROM permissions WHERE code IN ('employee:view-sensitive', 'wecom:sync');
