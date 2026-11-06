-- The rows normalized on the way up ('left', or a null status) are not restored: they described no state the
-- application knows, they are soft-deleted archives, and the values they carried cannot be told apart from
-- 'inactive' afterwards. Everything else is a plain drop.
ALTER TABLE employees
    DROP CONSTRAINT IF EXISTS employees_resign_date_only_when_resigned,
    DROP CONSTRAINT IF EXISTS employees_resign_after_hire,
    DROP CONSTRAINT IF EXISTS employees_resigned_has_date,
    DROP CONSTRAINT IF EXISTS employees_status_valid;
