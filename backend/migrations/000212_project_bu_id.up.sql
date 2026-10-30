-- Persist explicit BU attribution on projects (supports owners spanning multiple BUs
-- and prevents historical project BU drift when an owner changes department).
ALTER TABLE projects
    ADD COLUMN bu_id INT REFERENCES departments(id) ON DELETE SET NULL;

CREATE INDEX idx_projects_bu_id ON projects(bu_id) WHERE deleted_at IS NULL;

-- Backfill existing projects from their owner's primary/top-level department (BU).
WITH RECURSIVE dept_roots AS (
    SELECT d.id AS start_id, d.id AS curr_id, d.parent_id, d.name, 0 AS depth
    FROM departments d
    WHERE d.deleted_at IS NULL
    UNION ALL
    SELECT r.start_id, p.id, p.parent_id, p.name, r.depth + 1
    FROM dept_roots r
    JOIN departments p ON p.id = r.parent_id AND p.deleted_at IS NULL
    WHERE r.depth < 10
),
owner_primary_bu AS (
    SELECT DISTINCT ON (ed.employee_id)
        ed.employee_id,
        r.curr_id AS bu_id
    FROM employee_departments ed
    JOIN dept_roots r ON r.start_id = ed.department_id AND r.parent_id IS NULL
    ORDER BY ed.employee_id, ed.is_primary DESC, r.depth DESC, r.start_id ASC
)
UPDATE projects p
SET bu_id = ob.bu_id
FROM owner_primary_bu ob
WHERE p.owner_id = ob.employee_id
  AND p.bu_id IS NULL;
