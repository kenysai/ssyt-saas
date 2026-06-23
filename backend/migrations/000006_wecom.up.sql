-- Phase 6: WeCom Integration Module

-- WeCom callback events (for idempotency)
CREATE TABLE wecom_callback_events (
    id SERIAL PRIMARY KEY,
    event_id VARCHAR(100) UNIQUE, -- WeCom event ID for deduplication
    event_type VARCHAR(50) NOT NULL, -- change_contact, approval_status_change, etc.
    event_key VARCHAR(100), -- Event key for routing
    raw_payload JSONB NOT NULL, -- Original callback payload
    process_status VARCHAR(20) DEFAULT 'pending', -- pending, processing, processed, failed
    error_message TEXT,
    retry_count INTEGER DEFAULT 0,
    received_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    processed_at TIMESTAMP
);

CREATE INDEX idx_wecom_callback_events_event_id ON wecom_callback_events(event_id);
CREATE INDEX idx_wecom_callback_events_event_type ON wecom_callback_events(event_type);
CREATE INDEX idx_wecom_callback_events_status ON wecom_callback_events(process_status);
CREATE INDEX idx_wecom_callback_events_received_at ON wecom_callback_events(received_at);

-- Approval instances (business approvals via WeCom)
CREATE TABLE approval_instances (
    id SERIAL PRIMARY KEY,
    business_type VARCHAR(50) NOT NULL, -- offer, resignation, transfer
    business_id INTEGER NOT NULL, -- ID of the business entity
    wecom_instance_id VARCHAR(100) UNIQUE, -- WeCom approval instance ID
    approval_status VARCHAR(20) DEFAULT 'pending', -- pending, approved, rejected, cancelled
    title VARCHAR(255),
    initiator_id INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    approver_userids TEXT[], -- Array of WeCom user IDs
    raw_payload JSONB, -- Approval form data
    started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP,
    callback_received_at TIMESTAMP
);

CREATE INDEX idx_approval_instances_business_type ON approval_instances(business_type);
CREATE INDEX idx_approval_instances_business_id ON approval_instances(business_id);
CREATE INDEX idx_approval_instances_wecom_instance ON approval_instances(wecom_instance_id);
CREATE INDEX idx_approval_instances_status ON approval_instances(approval_status);
CREATE INDEX idx_approval_instances_initiator ON approval_instances(initiator_id);

-- WeCom sync records (organization/employee sync history)
CREATE TABLE wecom_sync_records (
    id SERIAL PRIMARY KEY,
    sync_type VARCHAR(50) NOT NULL, -- departments, employees, full
    status VARCHAR(20) DEFAULT 'pending', -- pending, running, completed, failed
    total_count INTEGER DEFAULT 0,
    success_count INTEGER DEFAULT 0,
    fail_count INTEGER DEFAULT 0,
    error_message TEXT,
    details_json JSONB, -- Sync details and errors
    started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP,
    triggered_by VARCHAR(100) -- manual, scheduled, callback
);

CREATE INDEX idx_wecom_sync_records_sync_type ON wecom_sync_records(sync_type);
CREATE INDEX idx_wecom_sync_records_status ON wecom_sync_records(status);
CREATE INDEX idx_wecom_sync_records_started_at ON wecom_sync_records(started_at);

-- Calendar events (WeCom calendar integration)
CREATE TABLE calendar_events (
    id SERIAL PRIMARY KEY,
    wecom_calendar_id VARCHAR(100), -- WeCom calendar event ID
    title VARCHAR(255) NOT NULL,
    description TEXT,
    organizer_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    start_time TIMESTAMP NOT NULL,
    end_time TIMESTAMP NOT NULL,
    location VARCHAR(255),
    meeting_url VARCHAR(500),
    status VARCHAR(20) DEFAULT 'scheduled', -- scheduled, cancelled, completed
    reminder_minutes INTEGER DEFAULT 15,
    is_all_day BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_calendar_events_wecom_id ON calendar_events(wecom_calendar_id);
CREATE INDEX idx_calendar_events_organizer ON calendar_events(organizer_id);
CREATE INDEX idx_calendar_events_status ON calendar_events(status);
CREATE INDEX idx_calendar_events_start_time ON calendar_events(start_time);
CREATE INDEX idx_calendar_events_deleted_at ON calendar_events(deleted_at);

-- Calendar event attendees
CREATE TABLE calendar_event_attendees (
    id SERIAL PRIMARY KEY,
    event_id INTEGER NOT NULL REFERENCES calendar_events(id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    response_status VARCHAR(20) DEFAULT 'pending', -- pending, accepted, declined, tentative
    responded_at TIMESTAMP,

    UNIQUE(event_id, employee_id)
);

CREATE INDEX idx_calendar_event_attendees_event_id ON calendar_event_attendees(event_id);
CREATE INDEX idx_calendar_event_attendees_employee_id ON calendar_event_attendees(employee_id);

-- Notifications (WeCom messages)
CREATE TABLE notifications (
    id SERIAL PRIMARY KEY,
    notification_type VARCHAR(50) NOT NULL, -- text, markdown, template_card
    to_userids TEXT[] NOT NULL, -- Array of WeCom user IDs
    to_partyids TEXT[], -- Array of department IDs
    to_tagids TEXT[], -- Array of tag IDs
    content TEXT NOT NULL,
    title VARCHAR(255), -- For markdown/card
    template_id VARCHAR(100), -- For template card
    template_data JSONB, -- Template card data
    send_status VARCHAR(20) DEFAULT 'pending', -- pending, sent, failed
    error_message TEXT,
    sent_at TIMESTAMP,
    created_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_notifications_type ON notifications(notification_type);
CREATE INDEX idx_notifications_status ON notifications(send_status);
CREATE INDEX idx_notifications_sent_at ON notifications(sent_at);
CREATE INDEX idx_notifications_created_by ON notifications(created_by);

-- WeCom access token cache (for internal use)
CREATE TABLE wecom_token_cache (
    id SERIAL PRIMARY KEY,
    corp_id VARCHAR(100) NOT NULL,
    agent_id INTEGER,
    access_token VARCHAR(500) NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    UNIQUE(corp_id, agent_id)
);

CREATE INDEX idx_wecom_token_cache_expires ON wecom_token_cache(expires_at);
