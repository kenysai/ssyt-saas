-- Rollback Phase 6: WeCom Integration Module

DROP TABLE IF EXISTS wecom_token_cache;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS calendar_event_attendees;
DROP TABLE IF EXISTS calendar_events;
DROP TABLE IF EXISTS wecom_sync_records;
DROP TABLE IF EXISTS approval_instances;
DROP TABLE IF EXISTS wecom_callback_events;
