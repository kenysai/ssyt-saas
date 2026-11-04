-- 000223: where a person worked, and when. employee_departments only ever holds today's answer, so a transfer has
-- no past: it overwrites the row and the month before the change can no longer be told. Settlement, utilisation and
-- headcount per month all read the department of that month, so the history has to exist from now on.
--
-- The table is the history, employee_departments stays the current view (every read keeps working unchanged).
-- Both are written by the same function in the same transaction from now on, so they cannot disagree.
--
-- valid_from is inclusive, valid_to exclusive (a transfer on the 15th closes the old record at the 15th and opens
-- the new one the same day, with no day counted twice or lost). Range types need btree_gist for the equality part
-- of the exclusion; the app's database role is the image's superuser, so installing it is part of the migration.

CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE employee_postings (
    id            SERIAL PRIMARY KEY,
    employee_id   INTEGER     NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    department_id INTEGER     NOT NULL REFERENCES departments(id) ON DELETE CASCADE,
    is_primary    BOOLEAN     NOT NULL DEFAULT FALSE,
    valid_from    DATE        NOT NULL,
    valid_to      DATE,
    source        VARCHAR(20) NOT NULL DEFAULT 'manual',
    reason        VARCHAR(200) NOT NULL DEFAULT '',
    created_by    VARCHAR(100) NOT NULL DEFAULT '',
    created_at    TIMESTAMP   NOT NULL DEFAULT NOW(),
    CONSTRAINT employee_postings_dates CHECK (valid_to IS NULL OR valid_to > valid_from),
    CONSTRAINT employee_postings_source CHECK (source IN ('baseline', 'manual', 'wecom', 'import')),
    -- one record per person and department at a time
    CONSTRAINT employee_postings_no_overlap EXCLUDE USING gist (
        employee_id WITH =, department_id WITH =, daterange(valid_from, valid_to, '[)') WITH &&
    ),
    -- and one main department at a time
    CONSTRAINT employee_postings_one_primary EXCLUDE USING gist (
        employee_id WITH =, daterange(valid_from, valid_to, '[)') WITH &&
    ) WHERE (is_primary)
);

CREATE INDEX idx_employee_postings_employee ON employee_postings (employee_id, valid_from DESC);
CREATE INDEX idx_employee_postings_department ON employee_postings (department_id, valid_from DESC);
CREATE INDEX idx_employee_postings_open ON employee_postings (employee_id) WHERE valid_to IS NULL;

-- The baseline: everything before today is the department the person is in today, which is the answer the system
-- has always given. It is not history and is not traced back — the record starts on the hiring date where there is
-- one, so a person's tenure is still counted from when they were hired.
INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source, reason)
SELECT ed.employee_id,
       ed.department_id,
       COALESCE(ed.is_primary, FALSE),
       COALESCE(e.hire_date, CURRENT_DATE),
       'baseline',
       '上线基线：此前的部门一律视为当前部门'
FROM employee_departments ed
JOIN employees e ON e.id = ed.employee_id;
