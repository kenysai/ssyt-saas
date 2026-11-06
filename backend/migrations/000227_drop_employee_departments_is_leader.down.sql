-- Restores the column with the value it can have: nobody leads a department here, because departments.leader_id is the
-- one that survived and the sync that fed this copy is gone. The index comes back because 000002 created it.

ALTER TABLE employee_departments ADD COLUMN IF NOT EXISTS is_leader BOOLEAN DEFAULT FALSE;
CREATE INDEX IF NOT EXISTS idx_employee_departments_is_leader ON employee_departments(is_leader);
