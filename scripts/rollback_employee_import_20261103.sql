-- Roll back the employee bulk import submitted at 2026-11-03 18:13:05 (POST /api/employees/import).
--
-- Source of truth: employee_audit_logs, which Import writes through Create/Update/importRoleRow.
--   * action='create'                      -> employee created by the import  => HARD-delete it
--   * action='update' + field_name/old/new -> field changed by the import     => put old_value back
-- Hard delete cascades to the employee's audit logs, department links, HR profile, salary, discipline records and
-- tracking notes. It is blocked (the script aborts, nothing is changed) if the new employee is already referenced by
-- project_assignments, allocation snapshots/adjustments, calendar events or certifications: the preview in step 2
-- lists those. Rows that merely point at the employee (users, assets, candidates, projects, departments leader...)
-- are set to NULL by the database.
-- A field is only restored if its current value still equals the imported value, so edits made by
-- someone else after the import are never overwritten.
--
-- NOT recoverable (the audit trail never stores their old value): telephone, english_name, alias,
-- external_position, hire_date, department assignments / primary department. They are listed at the end
-- as "manual review" for every employee the import touched by overwrite.
--
-- USAGE (run against production only after `pg_dump -t employees -t employee_audit_logs -t employee_departments`):
--   1. Run step 0 alone, check the audit event (user, duration) and fix the 3 values in step 1.
--   2. Run the whole file with psql. It ends in ROLLBACK, so it only previews.
--   3. Happy with the previews? Change the last line to COMMIT and run again.

-- ---------------------------------------------------------------------------------------------
-- 0. Find the import request in the audit trail (the window below is 18:13 Asia/Shanghai = 10:13 UTC).
-- ---------------------------------------------------------------------------------------------
SELECT id, occurred_at, user_id, user_name, status, duration_ms, summary
FROM audit_events
WHERE route = '/api/employees/import'
  AND occurred_at BETWEEN '2026-11-03 18:12:00+08' AND '2026-11-03 18:15:00+08'
ORDER BY occurred_at;

BEGIN;

-- ---------------------------------------------------------------------------------------------
-- 1. Parameters. employee_audit_logs.changed_at is a TIMESTAMP *without* time zone written with the
--    server's local clock (production dgt-postgres runs in UTC), so the window is converted with the session
--    TimeZone instead of a hard-coded one; check the preview below and widen the window if it shows no rows.
-- ---------------------------------------------------------------------------------------------
CREATE TEMP TABLE import_scope ON COMMIT DROP AS
SELECT e.user_id::text                                   AS changed_by,
       (e.occurred_at AT TIME ZONE current_setting('TimeZone')) - interval '5 seconds'                                        AS t_from,
       (e.occurred_at AT TIME ZONE current_setting('TimeZone')) + make_interval(secs => COALESCE(e.duration_ms, 0) / 1000.0 + 10) AS t_to
FROM audit_events e
WHERE e.route = '/api/employees/import'
  AND e.occurred_at BETWEEN '2026-11-03 18:13:00+08' AND '2026-11-03 18:13:10+08'
ORDER BY e.occurred_at DESC
LIMIT 1;

SELECT * FROM import_scope;   -- must be exactly one row

-- Audit rows written by the import
CREATE TEMP TABLE imp_logs ON COMMIT DROP AS
SELECT l.*
FROM employee_audit_logs l, import_scope s
WHERE l.changed_by = s.changed_by
  AND l.changed_at BETWEEN s.t_from AND s.t_to;

-- ---------------------------------------------------------------------------------------------
-- 2. Previews
-- ---------------------------------------------------------------------------------------------
SELECT 'created' AS kind, count(*) FROM imp_logs WHERE action = 'create'
UNION ALL SELECT 'updated employees', count(DISTINCT employee_id) FROM imp_logs WHERE action = 'update';

-- Employees that will be hard-deleted (includes ones already soft-deleted)
CREATE TEMP TABLE del_emp ON COMMIT DROP AS
SELECT DISTINCT e.id, e.employee_no, e.name FROM imp_logs l JOIN employees e ON e.id = l.employee_id WHERE l.action = 'create';
SELECT * FROM del_emp ORDER BY id;

-- Blockers: any row here makes the DELETE fail. Clean these up (or drop the employee from the delete list) first.
SELECT 'project_assignments' AS tbl, count(*) FROM project_assignments WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'monthly_allocation_snapshots', count(*) FROM monthly_allocation_snapshots WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'allocation_adjustments', count(*) FROM allocation_adjustments WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'calendar_events (organizer)', count(*) FROM calendar_events WHERE organizer_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'calendar_event_attendees', count(*) FROM calendar_event_attendees WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'employee_project_certifications', count(*) FROM employee_project_certifications WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'employee_client_certifications', count(*) FROM employee_client_certifications WHERE employee_id IN (SELECT id FROM del_emp);

-- Rows that will be detached (set to NULL), not deleted
SELECT 'users' AS tbl, count(*) FROM users WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'assets (manager/assigned)', count(*) FROM assets WHERE manager_id IN (SELECT id FROM del_emp) OR assigned_to IN (SELECT id FROM del_emp)
UNION ALL SELECT 'candidates', count(*) FROM candidates WHERE employee_id IN (SELECT id FROM del_emp)
UNION ALL SELECT 'projects (pm/owner)', count(*) FROM projects WHERE project_manager_id IN (SELECT id FROM del_emp) OR owner_id IN (SELECT id FROM del_emp);

-- Per employee+field: first old value -> last new value (what gets restored)
CREATE TEMP TABLE chg ON COMMIT DROP AS
SELECT employee_id, field_name,
       (array_agg(old_value ORDER BY id))[1]      AS old_value,
       (array_agg(new_value ORDER BY id DESC))[1] AS new_value
FROM imp_logs
WHERE action = 'update' AND field_name IS NOT NULL
  AND employee_id NOT IN (SELECT employee_id FROM imp_logs WHERE action = 'create')  -- those are deleted anyway
GROUP BY employee_id, field_name;

SELECT c.employee_id, e.employee_no, e.name, c.field_name, c.new_value AS imported, c.old_value AS restore_to
FROM chg c JOIN employees e ON e.id = c.employee_id
ORDER BY c.employee_id, c.field_name;

-- ---------------------------------------------------------------------------------------------
-- 3. Roll back
-- ---------------------------------------------------------------------------------------------

-- 3a. Employees created by the import: hard delete (cascades to their audit logs, salary, etc.)
DELETE FROM employees WHERE id IN (SELECT id FROM del_emp);

-- 3b. Overwritten fields (each guarded by "current value == imported value")
UPDATE employees e SET name = c.old_value, updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'name' AND e.name = c.new_value AND c.old_value <> '';

UPDATE employees e SET email = NULLIF(c.old_value, ''), updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'email' AND COALESCE(e.email, '') = c.new_value;

UPDATE employees e SET phone = NULLIF(c.old_value, ''), updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'phone' AND COALESCE(e.phone, '') = c.new_value;

UPDATE employees e SET position = NULLIF(c.old_value, ''), updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'position' AND COALESCE(e.position, '') = c.new_value;

UPDATE employees e SET base_level = c.old_value, updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'base_level' AND e.base_level = c.new_value AND c.old_value <> '';

UPDATE employees e SET base_city = NULLIF(c.old_value, ''), updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'base_city' AND COALESCE(e.base_city, '') = c.new_value;

UPDATE employees e SET company_id = NULLIF(c.old_value, '')::int, updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'company_id' AND COALESCE(e.company_id::text, '') = c.new_value;

UPDATE employees e SET is_project_resource = c.old_value::boolean, updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'is_project_resource' AND e.is_project_resource::text = c.new_value;

-- tech_stack: written both by overwrite rows and by role rows (stored as a comma-joined string)
UPDATE employees e SET tech_stack = CASE WHEN c.old_value = '' THEN '{}'::text[] ELSE string_to_array(c.old_value, ',') END,
                       updated_at = now()
FROM chg c WHERE c.employee_id = e.id AND c.field_name = 'tech_stack' AND array_to_string(e.tech_stack, ',') = c.new_value;

-- workplace is logged by name (names are unique); old name '' means no workplace
UPDATE employees e SET workplace_id = (SELECT w.id FROM workplaces w WHERE w.name = c.old_value LIMIT 1), updated_at = now()
FROM chg c
WHERE c.employee_id = e.id AND c.field_name = 'workplace'
  AND COALESCE((SELECT w.name FROM workplaces w WHERE w.id = e.workplace_id), '') = c.new_value
  AND (c.old_value = '' OR EXISTS (SELECT 1 FROM workplaces w WHERE w.name = c.old_value));

-- 3c. Leave a trail
-- (only for employees that still exist: the hard-deleted ones took their audit logs with them)
INSERT INTO employee_audit_logs (employee_id, action, changed_by, changed_at, remark)
SELECT DISTINCT employee_id, 'update', 'rollback-script', now(), 'Rolled back employee import of 2026-11-03 18:13:05'
FROM imp_logs WHERE employee_id NOT IN (SELECT id FROM del_emp);

-- ---------------------------------------------------------------------------------------------
-- 4. Manual review: overwritten employees whose telephone/english_name/alias/hire_date/departments
--    may have been changed too but cannot be restored from the audit trail.
-- ---------------------------------------------------------------------------------------------
SELECT DISTINCT e.id, e.employee_no, e.name
FROM imp_logs l JOIN employees e ON e.id = l.employee_id
WHERE l.action = 'update'
  AND l.employee_id NOT IN (SELECT employee_id FROM imp_logs WHERE action = 'create')
ORDER BY e.id;

ROLLBACK;   -- <- change to COMMIT once the previews above look right
