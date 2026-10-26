DROP INDEX IF EXISTS idx_assignment_tracking_notes_assignment;
DROP INDEX IF EXISTS idx_assignment_tracking_notes_project;
DROP INDEX IF EXISTS idx_assignment_tracking_notes_employee;
DROP TABLE IF EXISTS assignment_tracking_notes;

ALTER TABLE project_assignments
    DROP COLUMN IF EXISTS settlement_entity,
    DROP COLUMN IF EXISTS planned_cert_date,
    DROP COLUMN IF EXISTS cert_status,
    DROP COLUMN IF EXISTS mentor_name,
    DROP COLUMN IF EXISTS client_contact,
    DROP COLUMN IF EXISTS business_domain,
    DROP COLUMN IF EXISTS external_employee_no;
