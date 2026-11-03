-- 000218: the pay of an employee as a history, not one overwritten row.
--
-- employee_salary_records keeps the onboarding pay and every adjustment after it. Rows are only added or deleted
-- (a wrong entry is deleted and entered again; the audit log keeps the trace), never edited. The pay in force today
-- is the latest row whose effective_date is not in the future - it is derived, never stored twice.
-- employee_hr_profiles stays in the database (the data export still lists it) but nothing writes it any more.
--
-- employee:edit-salary is the right to write that history. It used to be implied by employee:edit + data scope
-- "all"; the roles that held both and could read the pay get it now, so nobody gains or loses anything.

CREATE TABLE employee_salary_records (
    id               SERIAL PRIMARY KEY,
    employee_id      INTEGER       NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    kind             VARCHAR(20)   NOT NULL CHECK (kind IN ('onboarding', 'adjustment')),
    salary           NUMERIC(12,2) NOT NULL CHECK (salary > 0),
    salary_frequency VARCHAR(20)   NOT NULL DEFAULT 'monthly' CHECK (salary_frequency IN ('monthly', 'annual', 'hourly')),
    effective_date   DATE          NOT NULL,
    reason           VARCHAR(500)  NOT NULL DEFAULT '',
    created_by       VARCHAR(100)  NOT NULL DEFAULT '',
    created_at       TIMESTAMP     NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_salary_records_onboarding ON employee_salary_records (employee_id) WHERE kind = 'onboarding';
CREATE UNIQUE INDEX uq_salary_records_date ON employee_salary_records (employee_id, effective_date);

-- The one row each employee had becomes the onboarding record.
INSERT INTO employee_salary_records (employee_id, kind, salary, salary_frequency, effective_date, reason, created_by, created_at)
SELECT p.employee_id, 'onboarding', p.salary,
       CASE WHEN p.salary_frequency IN ('monthly', 'annual', 'hourly') THEN p.salary_frequency ELSE 'monthly' END,
       COALESCE(p.effective_date, e.hire_date, p.created_at::date),
       COALESCE(p.notes, ''), 'migration', p.created_at
FROM employee_hr_profiles p
JOIN employees e ON e.id = p.employee_id
WHERE p.salary IS NOT NULL AND p.salary > 0;

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('employee:edit-salary', '编辑员工薪资', 'employee', 'edit-salary', 'employee:view-salary')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pay.id
FROM roles r
JOIN role_permissions rv ON rv.role_id = r.id
JOIN permissions pv ON pv.id = rv.permission_id AND pv.code = 'employee:view-salary'
JOIN role_permissions re ON re.role_id = r.id
JOIN permissions pe ON pe.id = re.permission_id AND pe.code = 'employee:edit'
CROSS JOIN permissions pay
WHERE r.data_scope = 'all' AND pay.code = 'employee:edit-salary'
ON CONFLICT DO NOTHING;
