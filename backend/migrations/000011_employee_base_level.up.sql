-- Add base_level field to employees table
ALTER TABLE employees ADD COLUMN base_level VARCHAR(20) DEFAULT 'junior';

-- Add comment
COMMENT ON COLUMN employees.base_level IS '员工公司等级: intern/junior/mid/senior/staff/expert';

-- Update existing employees to have default level
UPDATE employees SET base_level = 'junior' WHERE base_level IS NULL;