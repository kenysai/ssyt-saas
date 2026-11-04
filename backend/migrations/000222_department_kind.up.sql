-- What a department is for, not where it sits in the tree. A BU sells and carries projects, a delivery department
-- does the work, a function department (HR, finance) serves the company. Until the organization pages let someone
-- set it, the kind stands for the rule that was implicit until now: a top-level department is a BU, everything
-- below it delivers.
ALTER TABLE departments
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'delivery'
        CONSTRAINT departments_kind_check CHECK (kind IN ('bu', 'delivery', 'function'));

UPDATE departments SET kind = 'bu' WHERE parent_id IS NULL;

-- Projects name their BU by id and the BU lists filter on this column.
CREATE INDEX idx_departments_kind ON departments (kind) WHERE deleted_at IS NULL;
