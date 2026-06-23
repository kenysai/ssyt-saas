-- Remove WeCom department fields from departments table

DROP INDEX IF EXISTS idx_departments_wx_parent_id;
DROP INDEX IF EXISTS idx_departments_wx_dept_id;

ALTER TABLE departments RENAME COLUMN sort_order TO order_index;
ALTER TABLE departments DROP COLUMN IF EXISTS hide_dept;
ALTER TABLE departments DROP COLUMN IF EXISTS department_leader;
ALTER TABLE departments DROP COLUMN IF EXISTS wx_parent_id;
ALTER TABLE departments DROP COLUMN IF EXISTS wx_dept_id;
ALTER TABLE departments ADD COLUMN wecom_id VARCHAR(100) UNIQUE;
