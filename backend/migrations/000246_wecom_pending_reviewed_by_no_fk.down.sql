-- Rows reviewed by an identity without a users row (the reason the key was dropped) would fail this; roll back only
-- where every reviewed_by names a user.
ALTER TABLE wecom_sync_pending_changes
    ADD CONSTRAINT wecom_sync_pending_changes_reviewed_by_fkey
    FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL;
