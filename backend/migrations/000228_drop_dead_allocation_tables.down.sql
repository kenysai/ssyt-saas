-- 000228 down: recreate the three tables as 000004 left them. They come back empty -- there was nothing in them
-- to save, and the code that wrote them is gone as well.
CREATE TABLE IF NOT EXISTS monthly_allocation_snapshots (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    month DATE NOT NULL,
    total_pct INTEGER NOT NULL,
    is_valid BOOLEAN DEFAULT true,
    projects_json JSONB,
    calculation_version INTEGER DEFAULT 1,
    computed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    is_current BOOLEAN DEFAULT true,

    CONSTRAINT chk_monthly_allocation_total CHECK (total_pct >= 0 AND total_pct <= 500)
);

CREATE INDEX IF NOT EXISTS idx_monthly_allocation_snapshots_employee_id ON monthly_allocation_snapshots(employee_id);
CREATE INDEX IF NOT EXISTS idx_monthly_allocation_snapshots_month ON monthly_allocation_snapshots(month);
CREATE INDEX IF NOT EXISTS idx_monthly_allocation_snapshots_is_current ON monthly_allocation_snapshots(is_current);
CREATE UNIQUE INDEX IF NOT EXISTS idx_monthly_allocation_snapshots_unique ON monthly_allocation_snapshots(employee_id, month, calculation_version);

CREATE TABLE IF NOT EXISTS allocation_adjustments (
    id SERIAL PRIMARY KEY,
    assignment_id INTEGER NOT NULL REFERENCES project_assignments(id) ON DELETE RESTRICT,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    month DATE NOT NULL,
    original_pct INTEGER NOT NULL,
    adjusted_pct INTEGER NOT NULL,
    reason TEXT NOT NULL,
    approved_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    approved_at TIMESTAMP,
    created_by VARCHAR(100) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_adjustment_pct CHECK (adjusted_pct >= 0 AND adjusted_pct <= 100)
);

CREATE INDEX IF NOT EXISTS idx_allocation_adjustments_assignment_id ON allocation_adjustments(assignment_id);
CREATE INDEX IF NOT EXISTS idx_allocation_adjustments_employee_id ON allocation_adjustments(employee_id);
CREATE INDEX IF NOT EXISTS idx_allocation_adjustments_project_id ON allocation_adjustments(project_id);
CREATE INDEX IF NOT EXISTS idx_allocation_adjustments_month ON allocation_adjustments(month);

CREATE TABLE IF NOT EXISTS allocation_validation_runs (
    id SERIAL PRIMARY KEY,
    month DATE NOT NULL,
    total_employees INTEGER NOT NULL,
    valid_count INTEGER NOT NULL,
    invalid_count INTEGER NOT NULL,
    issues_json JSONB,
    computed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    computed_by VARCHAR(100)
);

CREATE INDEX IF NOT EXISTS idx_allocation_validation_runs_month ON allocation_validation_runs(month);
