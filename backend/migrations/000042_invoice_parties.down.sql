DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'invoice:manage-parties');
DELETE FROM permissions WHERE code = 'invoice:manage-parties';
DROP TABLE IF EXISTS invoice_parties;
