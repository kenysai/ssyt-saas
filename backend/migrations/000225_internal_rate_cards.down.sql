UPDATE roles
SET menu_codes = array_remove(menu_codes, 'menu:system-settings')
WHERE code = 'finance' AND 'menu:system-settings' = ANY (menu_codes);

DROP TABLE IF EXISTS internal_rate_cards;

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code IN ('settlement:view', 'settlement:manage'));

DELETE FROM permissions WHERE code IN ('settlement:view', 'settlement:manage');
