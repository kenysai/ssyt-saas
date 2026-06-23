-- Add WeCom user fields to employees table

ALTER TABLE employees ADD COLUMN IF NOT EXISTS telephone VARCHAR(50);
ALTER TABLE employees ADD COLUMN IF NOT EXISTS thumb_avatar VARCHAR(500);
ALTER TABLE employees ADD COLUMN IF NOT EXISTS qrcode VARCHAR(500);
ALTER TABLE employees ADD COLUMN IF NOT EXISTS english_name VARCHAR(100);
ALTER TABLE employees ADD COLUMN IF NOT EXISTS alias VARCHAR(100);
ALTER TABLE employees ADD COLUMN IF NOT EXISTS external_position VARCHAR(255);
ALTER TABLE employees ADD COLUMN IF NOT EXISTS main_department_id INTEGER;
ALTER TABLE employees ADD COLUMN IF NOT EXISTS hide_mobile BOOLEAN DEFAULT FALSE;
ALTER TABLE employees ADD COLUMN IF NOT EXISTS wecom_status INTEGER; -- 1=已激活, 2=已禁用, 4=未激活, 5=退出企业

-- Add index for main_department_id
CREATE INDEX IF NOT EXISTS idx_employees_main_department_id ON employees(main_department_id);
