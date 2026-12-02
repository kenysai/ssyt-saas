DROP INDEX IF EXISTS departments_wx_dept_id_live;
DROP INDEX IF EXISTS employees_wecom_userid_live;

-- A live row may have taken an id a deleted row kept: release the deleted ones first or the plain UNIQUE
-- below cannot be built.
UPDATE departments SET wx_dept_id = NULL WHERE wx_dept_id IS NOT NULL AND deleted_at IS NOT NULL;
UPDATE employees SET wecom_userid = NULL WHERE wecom_userid IS NOT NULL AND deleted_at IS NOT NULL;

ALTER TABLE departments ADD CONSTRAINT departments_wx_dept_id_key UNIQUE (wx_dept_id);
ALTER TABLE employees ADD CONSTRAINT employees_wecom_userid_key UNIQUE (wecom_userid);
