-- reviewed_by names the account that reviewed a staged change. That account can be an identity from outside users (a
-- WeCom userid, or the development mock login), and the foreign key to users(id) turned a review into a 500
-- (SQLSTATE 23503) instead of recording who did it. The audit columns elsewhere (audit_events.user_id,
-- invoices.created_by) are plain ids for the same reason: the auth layer names the actor, the local users table need
-- not know them.
ALTER TABLE wecom_sync_pending_changes
    DROP CONSTRAINT IF EXISTS wecom_sync_pending_changes_reviewed_by_fkey;
