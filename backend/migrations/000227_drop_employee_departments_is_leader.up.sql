-- 000227: employee_departments.is_leader goes away.
--
-- It was a third place saying who leads a department. The column that permissions and every reader use is
-- departments.leader_id, and since the postings landed even that is written from one path only (企业微信 suggests, an
-- administrator confirms). This column was written from the WeCom sync's is_leader_in_dept and from the employee
-- edit form, read back by the one endpoint that lists a person's departments, and used by nothing: no permission
-- check, no list filter, no label. Two answers to "who leads this department" can only drift apart, so the copy goes.

DROP INDEX IF EXISTS idx_employee_departments_is_leader;
ALTER TABLE employee_departments DROP COLUMN IF EXISTS is_leader;
