-- reverse of 000030_query_indexes.up.sql
DROP INDEX IF EXISTS idx_candidates_created_at;
DROP INDEX IF EXISTS idx_jobs_created_at;
DROP INDEX IF EXISTS idx_offers_created_at;
DROP INDEX IF EXISTS idx_notifications_created_at;
DROP INDEX IF EXISTS idx_assets_department_id;
DROP INDEX IF EXISTS idx_assets_deleted_at;
DROP INDEX IF EXISTS idx_assets_category_id;
DROP INDEX IF EXISTS idx_assets_manager_id;
DROP INDEX IF EXISTS idx_role_permissions_permission_id;
DROP INDEX IF EXISTS idx_wecom_pending_changes_wecom_id;
