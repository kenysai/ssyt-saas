-- A WeCom id belongs to a live record. A soft-deleted row keeps its wx_dept_id / wecom_userid, and the
-- plain UNIQUE counted deleted rows too: a department or a member WeCom brought back looked new to the
-- sync (its lookups skip deleted rows), was staged as a link or a create, and could never be approved —
-- the write collided inside its transaction and the API answered 500, for every such record, every time.
-- Index only the rows that can own the id.
ALTER TABLE departments DROP CONSTRAINT IF EXISTS departments_wx_dept_id_key;
CREATE UNIQUE INDEX IF NOT EXISTS departments_wx_dept_id_live
    ON departments (wx_dept_id) WHERE wx_dept_id IS NOT NULL AND deleted_at IS NULL;

ALTER TABLE employees DROP CONSTRAINT IF EXISTS employees_wecom_userid_key;
CREATE UNIQUE INDEX IF NOT EXISTS employees_wecom_userid_live
    ON employees (wecom_userid) WHERE wecom_userid IS NOT NULL AND deleted_at IS NULL;
