-- 000047: workplaces (belong to a company) + employees.workplace_id / base_city
CREATE TABLE workplaces (
    id          SERIAL PRIMARY KEY,
    company_id  INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    name        VARCHAR(100) NOT NULL,
    alias       VARCHAR(100) NOT NULL DEFAULT '',
    address     VARCHAR(255) NOT NULL DEFAULT '',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMP,
    CONSTRAINT uq_workplaces_id_company UNIQUE (id, company_id),
    CONSTRAINT chk_workplaces_name CHECK (btrim(name) <> '')
);
CREATE UNIQUE INDEX idx_workplaces_company_name_unique
    ON workplaces (company_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX idx_workplaces_company ON workplaces (company_id) WHERE deleted_at IS NULL;

-- The composite FK keeps an employee's workplace inside the employee's company even under
-- concurrent writes; MATCH SIMPLE skips it when company_id is NULL, hence the extra CHECK.
ALTER TABLE employees
    ADD COLUMN workplace_id INTEGER,
    ADD COLUMN base_city VARCHAR(50),
    ADD CONSTRAINT chk_employees_base_city CHECK (base_city IS NULL OR btrim(base_city) <> ''),
    ADD CONSTRAINT chk_employees_workplace_has_company CHECK (workplace_id IS NULL OR company_id IS NOT NULL),
    ADD CONSTRAINT fk_employees_workplace_company
        FOREIGN KEY (workplace_id, company_id) REFERENCES workplaces (id, company_id);

CREATE INDEX idx_employees_workplace_id ON employees (workplace_id) WHERE deleted_at IS NULL AND workplace_id IS NOT NULL;
CREATE INDEX idx_employees_base_city ON employees (base_city) WHERE deleted_at IS NULL AND base_city IS NOT NULL;
