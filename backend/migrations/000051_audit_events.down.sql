DROP TABLE IF EXISTS audit_events CASCADE;
DROP FUNCTION IF EXISTS audit_events_append_only();
DROP SEQUENCE IF EXISTS audit_events_id_seq;
DELETE FROM permissions WHERE code = 'audit:view';
