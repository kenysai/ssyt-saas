-- 000030: query indexes missing from live dev DB
-- Verified columns exist before creating each index.

-- candidates: time-ordered list queries
CREATE INDEX IF NOT EXISTS idx_candidates_created_at
    ON candidates(created_at DESC)
    WHERE deleted_at IS NULL;

-- jobs: time-ordered list queries
CREATE INDEX IF NOT EXISTS idx_jobs_created_at
    ON jobs(created_at DESC)
    WHERE deleted_at IS NULL;

-- offers: time-ordered list queries
CREATE INDEX IF NOT EXISTS idx_offers_created_at
    ON offers(created_at DESC)
    WHERE deleted_at IS NULL;

-- notifications: no deleted_at column on this table
CREATE INDEX IF NOT EXISTS idx_notifications_created_at
    ON notifications(created_at DESC);

-- assets: department_id filter (column added in 000016)
CREATE INDEX IF NOT EXISTS idx_assets_department_id
    ON assets(department_id)
    WHERE deleted_at IS NULL;

-- assets: soft-delete scans
CREATE INDEX IF NOT EXISTS idx_assets_deleted_at
    ON assets(deleted_at);

-- assets: category_id filter (column added in 000016)
CREATE INDEX IF NOT EXISTS idx_assets_category_id
    ON assets(category_id)
    WHERE deleted_at IS NULL;

-- assets: manager_id filter (column added in 000016)
CREATE INDEX IF NOT EXISTS idx_assets_manager_id
    ON assets(manager_id)
    WHERE deleted_at IS NULL;

-- role_permissions: permission_id lookup (only role_id index exists)
CREATE INDEX IF NOT EXISTS idx_role_permissions_permission_id
    ON role_permissions(permission_id);

-- wecom_sync_pending_changes: wecom_id lookup for dedup/upsert
CREATE INDEX IF NOT EXISTS idx_wecom_pending_changes_wecom_id
    ON wecom_sync_pending_changes(wecom_id);
