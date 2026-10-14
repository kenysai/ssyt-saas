DROP INDEX IF EXISTS idx_employees_base_city;
DROP INDEX IF EXISTS idx_employees_workplace_id;
ALTER TABLE employees
    DROP CONSTRAINT fk_employees_workplace_company,
    DROP CONSTRAINT chk_employees_workplace_has_company,
    DROP CONSTRAINT chk_employees_base_city,
    DROP COLUMN workplace_id,
    DROP COLUMN base_city;
DROP TABLE workplaces;
