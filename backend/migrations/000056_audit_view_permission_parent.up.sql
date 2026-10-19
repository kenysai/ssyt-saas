-- 000056: audit:view (000051) named "menu:system-settings" as its parent, a menu code that has no row in permissions
-- since 000040. Like the other view permissions added after that (dashboard:view, report:view, recruit:view) it is a
-- group of its own: no parent.
UPDATE permissions SET parent_code = NULL WHERE code = 'audit:view' AND parent_code = 'menu:system-settings';
