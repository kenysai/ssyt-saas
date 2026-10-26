-- 000204: extend project_assignments with onsite/client personnel management fields
-- and create assignment_tracking_notes for editable member tracking records.

ALTER TABLE project_assignments
    ADD COLUMN IF NOT EXISTS external_employee_no VARCHAR(64),
    ADD COLUMN IF NOT EXISTS business_domain VARCHAR(100),
    ADD COLUMN IF NOT EXISTS client_contact VARCHAR(100),
    ADD COLUMN IF NOT EXISTS mentor_name VARCHAR(100),
    ADD COLUMN IF NOT EXISTS cert_status VARCHAR(30),
    ADD COLUMN IF NOT EXISTS planned_cert_date DATE,
    ADD COLUMN IF NOT EXISTS settlement_entity VARCHAR(100);

CREATE TABLE IF NOT EXISTS assignment_tracking_notes (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    assignment_id INTEGER REFERENCES project_assignments(id) ON DELETE SET NULL,
    category VARCHAR(30) NOT NULL DEFAULT 'general',
    event_date DATE NOT NULL DEFAULT CURRENT_DATE,
    content TEXT NOT NULL,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    created_by VARCHAR(100) NOT NULL DEFAULT '',
    updated_by VARCHAR(100) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX IF NOT EXISTS idx_assignment_tracking_notes_employee
    ON assignment_tracking_notes (employee_id, is_pinned DESC, event_date DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_assignment_tracking_notes_project
    ON assignment_tracking_notes (project_id, is_pinned DESC, event_date DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_assignment_tracking_notes_assignment
    ON assignment_tracking_notes (assignment_id)
    WHERE deleted_at IS NULL;
