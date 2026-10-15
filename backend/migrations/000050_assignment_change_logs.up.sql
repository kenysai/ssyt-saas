-- 000050: change history of people on projects (who joined, left, moved, was re-shared, withdrawn, ...).
-- Rows are written by the application inside the same transaction as the change itself. Names are copied into
-- the row, so a person or project that is renamed or deleted later is still found by, and shown with, the name
-- it had. There are deliberately no foreign keys: the admin data import truncates the referenced tables without
-- CASCADE, and a log must survive that (same reasoning as auth_audit_log).
CREATE TABLE assignment_change_logs (
    id                      BIGSERIAL PRIMARY KEY,
    occurred_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    action                  VARCHAR(30)  NOT NULL
        CHECK (action IN ('join','leave','transfer','withdraw','rebalance','update',
                          'adjustment_create','adjustment_approve','remark')),
    employee_id             INTEGER      NOT NULL,
    employee_name           VARCHAR(255) NOT NULL,
    employee_no             VARCHAR(50),
    project_id              INTEGER,
    project_name            VARCHAR(255),
    to_project_id           INTEGER,
    to_project_name         VARCHAR(255),
    assignment_id           INTEGER,
    related_assignment_ids  INTEGER[]    NOT NULL DEFAULT '{}',
    batch_id                UUID,
    effective_date          DATE,
    before                  JSONB,
    after                   JSONB,
    remark                  TEXT CHECK (remark IS NULL OR char_length(remark) <= 500),
    operator_id             VARCHAR(64),
    operator_name           VARCHAR(100),
    source                  VARCHAR(10)  NOT NULL DEFAULT 'live' CHECK (source IN ('live','backfill')),
    backfill_key            VARCHAR(40),
    CONSTRAINT chk_assignment_change_remark CHECK (action <> 'remark' OR remark IS NOT NULL)
);

CREATE UNIQUE INDEX uq_assignment_change_logs_backfill ON assignment_change_logs(backfill_key) WHERE backfill_key IS NOT NULL;
CREATE INDEX idx_acl_occurred ON assignment_change_logs(occurred_at DESC, id DESC);
CREATE INDEX idx_acl_employee ON assignment_change_logs(employee_id, occurred_at DESC);
CREATE INDEX idx_acl_project ON assignment_change_logs(project_id);
CREATE INDEX idx_acl_to_project ON assignment_change_logs(to_project_id) WHERE to_project_id IS NOT NULL;
CREATE INDEX idx_acl_assignment ON assignment_change_logs(assignment_id);
CREATE INDEX idx_acl_batch ON assignment_change_logs(batch_id) WHERE batch_id IS NOT NULL;

-- ==== backfill ====
-- Everything below is the one-time backfill of what the tables still know. It is idempotent (backfill_key + ON
-- CONFLICT DO NOTHING) and apitest runs this part again on its own to prove it. Rows are marked source='backfill':
-- values are the CURRENT ones (the original ones are gone), operators are unknown unless the table kept them, and
-- a period created by splitting an assignment cannot be told from a real join.

INSERT INTO assignment_change_logs (occurred_at, action, employee_id, employee_name, employee_no, project_id, project_name,
    assignment_id, effective_date, after, source, backfill_key)
SELECT a.created_at::timestamptz, 'join', a.employee_id, e.name, e.employee_no, a.project_id, p.name,
    a.id, a.join_date,
    jsonb_strip_nulls(jsonb_build_object('allocation_pct', a.allocation_pct, 'role', a.role,
        'planned_leave', a.planned_leave, 'project_level', a.project_level, 'notes', a.notes)),
    'backfill', 'a:' || a.id || ':join'
FROM project_assignments a
JOIN employees e ON e.id = a.employee_id
JOIN projects p ON p.id = a.project_id
ON CONFLICT (backfill_key) WHERE backfill_key IS NOT NULL DO NOTHING;

INSERT INTO assignment_change_logs (occurred_at, action, employee_id, employee_name, employee_no, project_id, project_name,
    assignment_id, effective_date, before, after, source, backfill_key)
SELECT a.updated_at::timestamptz, 'leave', a.employee_id, e.name, e.employee_no, a.project_id, p.name,
    a.id, a.leave_date,
    jsonb_build_object('status', 'active', 'leave_date', NULL),
    jsonb_build_object('status', 'left', 'leave_date', to_char(a.leave_date, 'YYYY-MM-DD')),
    'backfill', 'a:' || a.id || ':leave'
FROM project_assignments a
JOIN employees e ON e.id = a.employee_id
JOIN projects p ON p.id = a.project_id
WHERE a.status = 'left' AND a.leave_date IS NOT NULL AND a.deleted_at IS NULL
ON CONFLICT (backfill_key) WHERE backfill_key IS NOT NULL DO NOTHING;

INSERT INTO assignment_change_logs (occurred_at, action, employee_id, employee_name, employee_no, project_id, project_name,
    assignment_id, before, remark, operator_id, operator_name, source, backfill_key)
SELECT a.deleted_at::timestamptz, 'withdraw', a.employee_id, e.name, e.employee_no, a.project_id, p.name,
    a.id,
    jsonb_strip_nulls(jsonb_build_object('allocation_pct', a.allocation_pct, 'join_date', to_char(a.join_date, 'YYYY-MM-DD'),
        'leave_date', to_char(a.leave_date, 'YYYY-MM-DD'), 'status', a.status)),
    left(a.withdrawn_reason, 500), a.withdrawn_by, u.name, 'backfill', 'a:' || a.id || ':withdraw'
FROM project_assignments a
JOIN employees e ON e.id = a.employee_id
JOIN projects p ON p.id = a.project_id
LEFT JOIN users u ON u.id = a.withdrawn_by
WHERE a.deleted_at IS NOT NULL
ON CONFLICT (backfill_key) WHERE backfill_key IS NOT NULL DO NOTHING;

INSERT INTO assignment_change_logs (occurred_at, action, employee_id, employee_name, employee_no, project_id, project_name,
    assignment_id, effective_date, before, after, remark, operator_id, operator_name, source, backfill_key)
SELECT j.created_at::timestamptz, 'adjustment_create', j.employee_id, e.name, e.employee_no, j.project_id, p.name,
    j.assignment_id, j.month,
    jsonb_build_object('pct', j.original_pct),
    jsonb_build_object('pct', j.adjusted_pct, 'adjustment_id', j.id, 'month', to_char(j.month, 'YYYY-MM')),
    left(j.reason, 500),
    CASE WHEN j.created_by = 'system' THEN NULL ELSE j.created_by END,
    CASE WHEN j.created_by = 'system' THEN NULL ELSE COALESCE(u.name, j.created_by) END,
    'backfill', 'adj:' || j.id || ':create'
FROM allocation_adjustments j
JOIN employees e ON e.id = j.employee_id
JOIN projects p ON p.id = j.project_id
LEFT JOIN users u ON u.id = j.created_by
ON CONFLICT (backfill_key) WHERE backfill_key IS NOT NULL DO NOTHING;

INSERT INTO assignment_change_logs (occurred_at, action, employee_id, employee_name, employee_no, project_id, project_name,
    assignment_id, effective_date, before, after, operator_name, source, backfill_key)
SELECT j.approved_at::timestamptz, 'adjustment_approve', j.employee_id, e.name, e.employee_no, j.project_id, p.name,
    j.assignment_id, j.month,
    jsonb_build_object('approved', false),
    jsonb_build_object('approved', true, 'adjustment_id', j.id, 'month', to_char(j.month, 'YYYY-MM')),
    ap.name, 'backfill', 'adj:' || j.id || ':approve'
FROM allocation_adjustments j
JOIN employees e ON e.id = j.employee_id
JOIN projects p ON p.id = j.project_id
LEFT JOIN employees ap ON ap.id = j.approved_by
WHERE j.approved_at IS NOT NULL
ON CONFLICT (backfill_key) WHERE backfill_key IS NOT NULL DO NOTHING;
