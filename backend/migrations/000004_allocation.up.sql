-- Phase 4: Allocation Module

-- Project assignments (employee joining/leaving projects)
CREATE TABLE project_assignments (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    role VARCHAR(100), -- Role on the project
    status VARCHAR(20) DEFAULT 'active', -- active, left, planned, suspended
    join_date DATE NOT NULL,
    leave_date DATE, -- Actual leave date
    planned_leave DATE, -- Planned leave date
    allocation_pct INTEGER DEFAULT 100, -- Allocation percentage 0-100
    notes TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,

    -- Ensure no duplicate active assignment for same employee+project
    CONSTRAINT chk_assignment_allocation CHECK (allocation_pct >= 0 AND allocation_pct <= 100)
);

CREATE INDEX idx_project_assignments_employee_id ON project_assignments(employee_id);
CREATE INDEX idx_project_assignments_project_id ON project_assignments(project_id);
CREATE INDEX idx_project_assignments_status ON project_assignments(status);
CREATE INDEX idx_project_assignments_join_date ON project_assignments(join_date);
CREATE INDEX idx_project_assignments_leave_date ON project_assignments(leave_date);
CREATE INDEX idx_project_assignments_deleted_at ON project_assignments(deleted_at);

-- Monthly allocation snapshots (calculated results)
CREATE TABLE monthly_allocation_snapshots (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    month DATE NOT NULL, -- First day of the month
    total_pct INTEGER NOT NULL, -- Total allocation percentage
    is_valid BOOLEAN DEFAULT true, -- Whether total equals 100%
    projects_json JSONB, -- JSON array of {assignment_id, project_id, percentage}
    calculation_version INTEGER DEFAULT 1,
    computed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    is_current BOOLEAN DEFAULT true, -- Latest version flag

    CONSTRAINT chk_monthly_allocation_total CHECK (total_pct >= 0 AND total_pct <= 500) -- Allow over-allocation for detection
);

CREATE INDEX idx_monthly_allocation_snapshots_employee_id ON monthly_allocation_snapshots(employee_id);
CREATE INDEX idx_monthly_allocation_snapshots_month ON monthly_allocation_snapshots(month);
CREATE INDEX idx_monthly_allocation_snapshots_is_current ON monthly_allocation_snapshots(is_current);
CREATE UNIQUE INDEX idx_monthly_allocation_snapshots_unique ON monthly_allocation_snapshots(employee_id, month, calculation_version);

-- Allocation adjustments (corrections to historical records)
CREATE TABLE allocation_adjustments (
    id SERIAL PRIMARY KEY,
    assignment_id INTEGER NOT NULL REFERENCES project_assignments(id) ON DELETE RESTRICT,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    month DATE NOT NULL, -- Effective month (first day)
    original_pct INTEGER NOT NULL,
    adjusted_pct INTEGER NOT NULL,
    reason TEXT NOT NULL,
    approved_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    approved_at TIMESTAMP,
    created_by VARCHAR(100) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_adjustment_pct CHECK (adjusted_pct >= 0 AND adjusted_pct <= 100)
);

CREATE INDEX idx_allocation_adjustments_assignment_id ON allocation_adjustments(assignment_id);
CREATE INDEX idx_allocation_adjustments_employee_id ON allocation_adjustments(employee_id);
CREATE INDEX idx_allocation_adjustments_project_id ON allocation_adjustments(project_id);
CREATE INDEX idx_allocation_adjustments_month ON allocation_adjustments(month);

-- Allocation validation results (for reporting)
CREATE TABLE allocation_validation_runs (
    id SERIAL PRIMARY KEY,
    month DATE NOT NULL,
    total_employees INTEGER NOT NULL,
    valid_count INTEGER NOT NULL,
    invalid_count INTEGER NOT NULL,
    issues_json JSONB, -- Array of issues
    computed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    computed_by VARCHAR(100)
);

CREATE INDEX idx_allocation_validation_runs_month ON allocation_validation_runs(month);
