-- Rollback Phase 2

ALTER TABLE departments DROP CONSTRAINT IF EXISTS fk_departments_leader;

DROP TABLE IF EXISTS employee_audit_logs;
DROP TABLE IF EXISTS employee_departments;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS departments;