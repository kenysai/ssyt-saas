DROP TABLE IF EXISTS invoices;
DROP TABLE IF EXISTS invoice_sellers;

DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code IN
    ('menu:tools', 'invoice:view', 'invoice:create', 'invoice:void', 'invoice:manage-sellers'));
DELETE FROM permissions WHERE code IN
    ('menu:tools', 'invoice:view', 'invoice:create', 'invoice:void', 'invoice:manage-sellers');

UPDATE roles SET menu_codes = array_remove(menu_codes, 'menu:tools');
DELETE FROM user_roles WHERE role_id IN (SELECT id FROM roles WHERE code = 'finance');
DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code = 'finance');
DELETE FROM roles WHERE code = 'finance';
