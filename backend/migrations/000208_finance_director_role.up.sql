-- 000208: the finance role is the finance director, not an invoicing clerk.
--
-- 000037 created it as "财务 / Finance staff who issue invoices" with the dashboard and the toolbox only, while the
-- deployments that run it (dev first) had already turned it into the finance director: it reads the whole company's
-- employee records and their pay (cost control), the project pages behind its invoices, and the reports that tie the
-- two together. Those grants lived only in that database, so a fresh deployment got a much narrower role and the
-- finance director's pages answered 403 there.
--
-- This migration makes the role definition itself say so. It stays read-only outside the invoice tool: no
-- employee:create/edit, no project:edit, no department:edit - the director reads pay and cost, it does not keep
-- either record. Code 'finance' is unchanged (roles, mock identities and every existing user_role point at it).

UPDATE roles
SET name = '财务总监',
    description = '财务总监，可查看全公司员工薪资、发票、项目及数据报表'
WHERE code = 'finance';

-- Its pages: the employees it costs, and the reports it reads them through.
UPDATE roles SET menu_codes = array_append(menu_codes, 'menu:employees')
WHERE code = 'finance' AND NOT ('menu:employees' = ANY (menu_codes));

UPDATE roles SET menu_codes = array_append(menu_codes, 'menu:reports')
WHERE code = 'finance' AND NOT ('menu:reports' = ANY (menu_codes));

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'finance' AND p.code IN ('employee:view', 'employee:view-sensitive', 'report:view')
ON CONFLICT DO NOTHING;
