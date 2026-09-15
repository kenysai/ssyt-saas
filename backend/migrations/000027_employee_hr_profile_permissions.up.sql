-- HR-sensitive employee data, isolated from the generally-visible employees table.
-- Access is gated by the employee:view-sensitive permission (GET/PUT /employees/:id/hr-profile).
CREATE TABLE employee_hr_profiles (
    employee_id INTEGER PRIMARY KEY REFERENCES employees(id) ON DELETE CASCADE,
    salary NUMERIC(12,2),
    salary_frequency VARCHAR(20),              -- monthly, annual, hourly, ...
    effective_date DATE,                        -- salary effective date
    notes TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- New permissions: sensitive employee data + WeCom sync management
-- (no menu:wecom — WeCom sync lives inside employee management, gated by wecom:sync)
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('employee:view-sensitive', '查看员工敏感信息', 'employee', 'view-sensitive', 'employee:view'),
    ('wecom:sync', '企业微信同步', 'wecom', 'sync', NULL);

-- Grant to admin (all new permissions) and hr (sensitive data + wecom sync)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin' AND p.code IN ('employee:view-sensitive', 'wecom:sync');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'hr' AND p.code IN ('employee:view-sensitive', 'wecom:sync');
