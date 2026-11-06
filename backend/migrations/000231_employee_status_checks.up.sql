-- 000231: the four things an employee row must never say.
--
-- Every count in the system now reads status, hire_date and resign_date together (employment.EmployedOn), so a row
-- that contradicts itself makes the answer depend on which clause a query happens to check first. That is the class
-- of bug the last four stages removed: a resignation is one act, written by one statement that sets the status and
-- the date together, and a hire cannot end before it starts.
--
-- Audited against production before writing this: no row has a null or unknown status, a resignation without a
-- date, a resignation before the hire date, or a resignation date while not resigned. Two soft-deleted rows
-- imported from a spreadsheet in June carry status 'left', which is an assignment status and not an employee one;
-- they have no dates and are invisible everywhere, so they become 'inactive' rather than being given a resignation
-- date they never had.

UPDATE employees SET status = 'inactive'
WHERE status IS NULL OR status NOT IN ('active', 'inactive', 'resigned', 'pending');

ALTER TABLE employees
    ADD CONSTRAINT employees_status_valid
        CHECK (status IS NOT NULL AND status IN ('active', 'inactive', 'resigned', 'pending')),
    ADD CONSTRAINT employees_resigned_has_date
        CHECK (status <> 'resigned' OR resign_date IS NOT NULL),
    ADD CONSTRAINT employees_resign_after_hire
        CHECK (resign_date IS NULL OR hire_date IS NULL OR resign_date >= hire_date),
    ADD CONSTRAINT employees_resign_date_only_when_resigned
        CHECK (resign_date IS NULL OR status = 'resigned');
