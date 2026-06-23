-- Remove WeCom user fields from employees table

DROP INDEX IF EXISTS idx_employees_main_department_id;

ALTER TABLE employees DROP COLUMN IF EXISTS telephone;
ALTER TABLE employees DROP COLUMN IF EXISTS thumb_avatar;
ALTER TABLE employees DROP COLUMN IF EXISTS qrcode;
ALTER TABLE employees DROP COLUMN IF EXISTS english_name;
ALTER TABLE employees DROP COLUMN IF EXISTS alias;
ALTER TABLE employees DROP COLUMN IF EXISTS external_position;
ALTER TABLE employees DROP COLUMN IF EXISTS main_department_id;
ALTER TABLE employees DROP COLUMN IF EXISTS hide_mobile;
ALTER TABLE employees DROP COLUMN IF EXISTS wecom_status;
