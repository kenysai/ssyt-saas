-- Employees that belong to departments but have none flagged primary (imports and
-- older code paths never set is_primary) made the department reports count nobody.
-- Pick one per employee: the WeCom main department (employees.main_department_id is a
-- WeCom department id, matched against departments.wx_dept_id) when it is among
-- their departments, otherwise the earliest assignment. Soft-deleted departments
-- are never chosen. Employees that already have a primary are untouched.
UPDATE employee_departments ed
SET is_primary = TRUE
FROM (
    SELECT DISTINCT ON (x.employee_id) x.id
    FROM employee_departments x
    JOIN employees e ON e.id = x.employee_id AND e.deleted_at IS NULL
    JOIN departments d ON d.id = x.department_id AND d.deleted_at IS NULL
    WHERE NOT EXISTS (
        SELECT 1 FROM employee_departments p
        WHERE p.employee_id = x.employee_id AND p.is_primary
    )
    ORDER BY x.employee_id,
             (d.wx_dept_id IS NOT NULL AND d.wx_dept_id = e.main_department_id) DESC,
             x.created_at,
             x.id
) pick
WHERE ed.id = pick.id;
