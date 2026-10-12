-- Which local department each WeCom department stands for.
--
-- The local department tree was built by hand and does not mirror WeCom's, so a WeCom department id means
-- nothing here until someone says which local department it is. Several WeCom departments may stand for one
-- local department (WeCom is often finer), so this is its own table and not a column on departments.
-- Syncing employees reads it to give them their departments; without it an employee gets none.
CREATE TABLE wecom_department_map (
    wx_dept_id    INTEGER PRIMARY KEY,
    department_id INTEGER NOT NULL REFERENCES departments(id),
    mapped_by     VARCHAR(64) NOT NULL,
    mapped_at     TIMESTAMP NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_wecom_department_map_department ON wecom_department_map (department_id);
