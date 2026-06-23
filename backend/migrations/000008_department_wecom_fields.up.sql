-- Add WeCom department fields to departments table

-- Change wecom_id from VARCHAR to INTEGER if needed
ALTER TABLE departments DROP COLUMN IF EXISTS wecom_id;
ALTER TABLE departments ADD COLUMN IF NOT EXISTS wx_dept_id INTEGER UNIQUE;
ALTER TABLE departments ADD COLUMN IF NOT EXISTS wx_parent_id INTEGER;
ALTER TABLE departments ADD COLUMN IF NOT EXISTS department_leader TEXT; -- 部门负责人UserID列表，逗号分隔
ALTER TABLE departments ADD COLUMN IF NOT EXISTS hide_dept BOOLEAN DEFAULT FALSE; -- 是否隐藏该部门

-- Rename order_index to sort_order if needed, or add sort_order
ALTER TABLE departments RENAME COLUMN order_index TO sort_order;

-- Add indexes
CREATE INDEX IF NOT EXISTS idx_departments_wx_dept_id ON departments(wx_dept_id);
CREATE INDEX IF NOT EXISTS idx_departments_wx_parent_id ON departments(wx_parent_id);
