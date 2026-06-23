-- Phase 2: Organization / Employee

-- Departments table
CREATE TABLE departments (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    parent_id INTEGER REFERENCES departments(id) ON DELETE SET NULL,
    leader_id INTEGER, -- Will reference employees table later
    wecom_id VARCHAR(100) UNIQUE, -- WeCom department ID for sync
    order_index INTEGER DEFAULT 0,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_departments_parent_id ON departments(parent_id);
CREATE INDEX idx_departments_wecom_id ON departments(wecom_id);
CREATE INDEX idx_departments_deleted_at ON departments(deleted_at);

-- Employees table
CREATE TABLE employees (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    employee_no VARCHAR(50) UNIQUE NOT NULL,
    wecom_userid VARCHAR(100) UNIQUE, -- WeCom user ID
    email VARCHAR(255),
    phone VARCHAR(50),
    avatar VARCHAR(500),
    gender VARCHAR(10), -- male, female
    position VARCHAR(255), -- Job position title
    status VARCHAR(20) DEFAULT 'active', -- active, inactive, resigned, pending
    hire_date DATE,
    resign_date DATE,
    birth_date DATE,
    identity_number VARCHAR(50), -- ID card number (encrypted)
    address TEXT,
    emergency_contact VARCHAR(255),
    emergency_phone VARCHAR(50),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_employees_employee_no ON employees(employee_no);
CREATE INDEX idx_employees_wecom_userid ON employees(wecom_userid);
CREATE INDEX idx_employees_status ON employees(status);
CREATE INDEX idx_employees_deleted_at ON employees(deleted_at);

-- Employee-Department relationship (multi-department support)
CREATE TABLE employee_departments (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    department_id INTEGER NOT NULL REFERENCES departments(id) ON DELETE CASCADE,
    is_leader BOOLEAN DEFAULT FALSE,
    is_primary BOOLEAN DEFAULT FALSE, -- Primary department
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(employee_id, department_id)
);

CREATE INDEX idx_employee_departments_employee_id ON employee_departments(employee_id);
CREATE INDEX idx_employee_departments_department_id ON employee_departments(department_id);
CREATE INDEX idx_employee_departments_is_leader ON employee_departments(is_leader);

-- Employee audit logs
CREATE TABLE employee_audit_logs (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    action VARCHAR(50) NOT NULL, -- create, update, resign, etc.
    field_name VARCHAR(100), -- Which field was changed
    old_value TEXT,
    new_value TEXT,
    changed_by VARCHAR(100), -- User ID who made the change
    changed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    remark TEXT
);

CREATE INDEX idx_employee_audit_logs_employee_id ON employee_audit_logs(employee_id);
CREATE INDEX idx_employee_audit_logs_changed_at ON employee_audit_logs(changed_at);

-- Update departments.leader_id to reference employees
ALTER TABLE departments ADD CONSTRAINT fk_departments_leader
    FOREIGN KEY (leader_id) REFERENCES employees(id) ON DELETE SET NULL;