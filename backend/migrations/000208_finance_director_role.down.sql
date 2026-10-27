-- Back to the invoicing clerk of 000037. The invoice permissions stay: 000037 grants them, this migration never
-- touched them.
DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE code = 'finance')
  AND permission_id IN (SELECT id FROM permissions WHERE code IN ('employee:view', 'employee:view-sensitive', 'report:view'));

UPDATE roles
SET menu_codes = array_remove(array_remove(menu_codes, 'menu:employees'), 'menu:reports')
WHERE code = 'finance';

UPDATE roles
SET name = '财务',
    description = 'Finance staff who issue invoices'
WHERE code = 'finance';
