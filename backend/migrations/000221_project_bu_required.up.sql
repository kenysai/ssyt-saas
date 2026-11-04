-- A project always belongs to a BU: that attribution decides which BU carries the project, and inferring it from the
-- owner made it follow whoever happened to hold the project. With the column NOT NULL the rule is enforced by the
-- database, not by each write path remembering it.
--
-- Rows created before this migration are attributed the way 000212 did it: from the owner's top-level department.
-- A live row with neither a BU nor an owner cannot be attributed without guessing, so it stops the migration and is
-- left for a person to place, rather than being given a silent default.
WITH RECURSIVE dept_roots AS (
    SELECT d.id AS start_id, d.id AS curr_id, d.parent_id, 0 AS depth
    FROM departments d
    WHERE d.deleted_at IS NULL
    UNION ALL
    SELECT r.start_id, p.id, p.parent_id, r.depth + 1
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

-- A deleted project is no longer read anywhere, so its BU means nothing; the row still has to satisfy NOT NULL, so it
-- takes the first BU rather than sending a person to place a project they cannot see.
UPDATE projects p
SET bu_id = (SELECT id FROM departments WHERE parent_id IS NULL AND deleted_at IS NULL ORDER BY id LIMIT 1)
WHERE p.bu_id IS NULL AND p.deleted_at IS NOT NULL;

DO $$
DECLARE missing INT;
BEGIN
    SELECT count(*) INTO missing FROM projects WHERE bu_id IS NULL;
    IF missing > 0 THEN
        RAISE EXCEPTION 'projects.bu_id cannot be NOT NULL yet: % project(s) have no BU and no owner to infer one from; give each of them a BU first', missing
            USING HINT = 'SELECT id, name FROM projects WHERE bu_id IS NULL;';
    END IF;
END $$;

-- Deleting a BU that projects still sit in would silently move their attribution, so the delete is refused and the
-- projects are moved by hand (the same rule clients already have for active projects).
ALTER TABLE projects DROP CONSTRAINT projects_bu_id_fkey;
ALTER TABLE projects
    ADD CONSTRAINT projects_bu_id_fkey FOREIGN KEY (bu_id) REFERENCES departments(id) ON DELETE RESTRICT;

ALTER TABLE projects ALTER COLUMN bu_id SET NOT NULL;
