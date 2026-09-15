-- Staged create/update proposals from a WeCom org sync run (or a live
-- contact-change callback), awaiting human review before being written to
-- departments/employees.
CREATE TABLE wecom_sync_pending_changes (
    id SERIAL PRIMARY KEY,
    sync_record_id INTEGER NOT NULL REFERENCES wecom_sync_records(id) ON DELETE CASCADE,
    entity_type VARCHAR(20) NOT NULL,          -- 'department' | 'employee'
    wecom_id VARCHAR(100) NOT NULL,            -- wx_dept_id (as text) or wecom_userid
    local_entity_id INTEGER,                   -- NULL when change_type = 'create'
    change_type VARCHAR(20) NOT NULL,          -- 'create' | 'conflict'
    proposed_data JSONB NOT NULL,
    current_data JSONB,
    diff_fields TEXT[] NOT NULL DEFAULT '{}',
    status VARCHAR(20) NOT NULL DEFAULT 'pending', -- 'pending' | 'approved' | 'rejected'
    reviewed_by VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_wecom_pending_changes_sync_record ON wecom_sync_pending_changes(sync_record_id);
CREATE INDEX idx_wecom_pending_changes_status ON wecom_sync_pending_changes(status);
CREATE INDEX idx_wecom_pending_changes_entity_type ON wecom_sync_pending_changes(entity_type);
