-- 000209 took the pay away from the recruiter role by taking employee:view-sensitive away, and that permission also
-- guards the birth date, the address and the emergency contact in the employee payload - so hr lost the contacts it
-- onboards with along with the salary it should not read. This splits the one permission into the two things it was
-- standing for:
--
--   employee:view-salary     the salary history behind GET/PUT /employees/:id/hr-profile, and the pay a candidate's
--                            employee draft offers to write
--   employee:view-sensitive  the birth date, the address and the emergency contact in the employee payload
--
-- Whoever reads the pay today (admin, hr_director, bu_leader, finance) keeps reading it; hr gets the personal fields
-- back and still cannot see what anybody earns.

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('employee:view-salary', '查看员工薪资', 'employee', 'view-salary', 'employee:view')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, pay.id
FROM role_permissions rp
JOIN permissions sensitive ON sensitive.id = rp.permission_id AND sensitive.code = 'employee:view-sensitive'
CROSS JOIN permissions pay
WHERE pay.code = 'employee:view-salary'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'hr' AND p.code = 'employee:view-sensitive'
ON CONFLICT DO NOTHING;
