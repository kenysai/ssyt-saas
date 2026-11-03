-- 000219: reward and penalty records of an employee, with attachments (kept in the database: the project has no
-- file store, and a record has at most 5 files of at most 10 MB).
--
-- Rows are only added or deleted (a wrong entry is deleted and entered again; the audit log keeps the trace).
-- employee:view-discipline reads them, employee:edit-discipline writes them; both work inside the caller's data
-- scope. They are separate from the pay permissions: finance reads pay and no discipline, hr the other way round.

CREATE TABLE employee_discipline_records (
    id          SERIAL PRIMARY KEY,
    employee_id INTEGER       NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    kind        VARCHAR(20)   NOT NULL CHECK (kind IN ('reward', 'penalty')),
    category    VARCHAR(30)   NOT NULL,
    amount      NUMERIC(12,2) CHECK (amount IS NULL OR amount >= 0),
    occurred_on DATE          NOT NULL,
    reason      VARCHAR(2000) NOT NULL,
    created_by  VARCHAR(100)  NOT NULL DEFAULT '',
    created_at  TIMESTAMP     NOT NULL DEFAULT NOW(),
    CONSTRAINT discipline_category_matches_kind CHECK (
        (kind = 'reward'  AND category IN ('commendation', 'bonus', 'honor')) OR
        (kind = 'penalty' AND category IN ('notice', 'warning', 'demerit', 'fine', 'other')))
);
CREATE INDEX idx_discipline_records_employee ON employee_discipline_records (employee_id, occurred_on DESC);

CREATE TABLE employee_discipline_attachments (
    id           SERIAL PRIMARY KEY,
    record_id    INTEGER      NOT NULL REFERENCES employee_discipline_records(id) ON DELETE CASCADE,
    file_name    VARCHAR(255) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size         INTEGER      NOT NULL CHECK (size > 0 AND size <= 10485760),
    data         BYTEA        NOT NULL,
    uploaded_by  VARCHAR(100) NOT NULL DEFAULT '',
    uploaded_at  TIMESTAMP    NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_discipline_attachments_record ON employee_discipline_attachments (record_id);

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('employee:view-discipline', '查看员工奖惩', 'employee', 'view-discipline', 'employee:view'),
    ('employee:edit-discipline', '编辑员工奖惩', 'employee', 'edit-discipline', 'employee:view-discipline')
ON CONFLICT (code) DO NOTHING;

-- hr-side roles and the managers (their data scope limits them to their own department subtree)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r
CROSS JOIN permissions p
WHERE r.code IN ('admin', 'hr_director', 'hr', 'manager', 'bu_leader')
  AND p.code IN ('employee:view-discipline', 'employee:edit-discipline')
ON CONFLICT DO NOTHING;
