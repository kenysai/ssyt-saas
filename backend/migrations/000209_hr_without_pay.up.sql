-- 000209: hr keeps the employee records, not their pay.
--
-- employee:view-sensitive opens the HR profile (the salary history) and the personal fields the employee payload
-- carries for it. Recruiting and keeping the employee records does not need the company's payroll, so the recruiter
-- role loses it: the HR director and the finance director are the ones who read what the company pays. The
-- deployments that run this role had already taken it away by hand; this makes the role definition itself say so.
--
-- The same permission also guards the birth date, the address and the emergency contact, so hr stops seeing those
-- too (a smaller share of the profile than the pay it is named after). Give it back only by splitting the salary
-- out of this permission, never by handing payroll to every recruiter.

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'hr')
  AND permission_id IN (SELECT id FROM permissions WHERE code = 'employee:view-sensitive');
