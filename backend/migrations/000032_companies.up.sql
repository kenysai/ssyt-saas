-- 000032: companies + per-company employee number rules

CREATE TABLE IF NOT EXISTS companies (
    id SERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    employee_no_prefix VARCHAR(20) NOT NULL DEFAULT '',
    employee_no_width INTEGER NOT NULL DEFAULT 5 CHECK (employee_no_width BETWEEN 1 AND 12),
    employee_no_next INTEGER NOT NULL DEFAULT 1 CHECK (employee_no_next >= 0),
    is_wecom_synced BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_companies_name_unique
    ON companies(name) WHERE deleted_at IS NULL;

-- at most one non-deleted company is the WeCom-synced one
CREATE UNIQUE INDEX IF NOT EXISTS idx_companies_wecom_synced_unique
    ON companies(is_wecom_synced) WHERE is_wecom_synced = TRUE AND deleted_at IS NULL;

ALTER TABLE employees ADD COLUMN IF NOT EXISTS company_id INTEGER REFERENCES companies(id);
CREATE INDEX IF NOT EXISTS idx_employees_company_id ON employees(company_id) WHERE deleted_at IS NULL;

-- Seed the default company. next = max numeric suffix of existing SS<digits> numbers + 1.
INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next, is_wecom_synced)
SELECT '我司', 'SS', 5,
       COALESCE((SELECT MAX(SUBSTRING(employee_no FROM 3)::BIGINT) + 1
                 FROM employees
                 WHERE employee_no ~ '^SS[0-9]{1,9}$'), 1),
       TRUE
WHERE NOT EXISTS (SELECT 1 FROM companies WHERE name = '我司' AND deleted_at IS NULL);

UPDATE employees
SET company_id = (SELECT id FROM companies WHERE name = '我司' AND deleted_at IS NULL)
WHERE company_id IS NULL;
