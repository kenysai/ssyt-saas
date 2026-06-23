-- Users table (links wework user to internal system)
CREATE TABLE users (
    id VARCHAR(64) PRIMARY KEY,              -- wework user_id
    employee_id INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    name VARCHAR(100) NOT NULL,
    avatar VARCHAR(500),
    status VARCHAR(20) NOT NULL DEFAULT 'active',  -- active, inactive, suspended
    last_login_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP
);

CREATE INDEX idx_users_employee_id ON users(employee_id);
CREATE INDEX idx_users_status ON users(status);

-- Roles table
CREATE TABLE roles (
    id SERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    menu_codes TEXT[] NOT NULL DEFAULT '{}',   -- array of menu permission codes
    is_system BOOLEAN NOT NULL DEFAULT false,  -- system roles cannot be deleted
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- User-Role mapping
CREATE TABLE user_roles (
    user_id VARCHAR(64) REFERENCES users(id) ON DELETE CASCADE,
    role_id INTEGER REFERENCES roles(id) ON DELETE CASCADE,
    assigned_at TIMESTAMP NOT NULL DEFAULT NOW(),
    assigned_by VARCHAR(64) REFERENCES users(id),
    PRIMARY KEY (user_id, role_id)
);

CREATE INDEX idx_user_roles_user_id ON user_roles(user_id);
CREATE INDEX idx_user_roles_role_id ON user_roles(role_id);

-- Permissions table (for future button-level permissions)
CREATE TABLE permissions (
    id SERIAL PRIMARY KEY,
    code VARCHAR(100) UNIQUE NOT NULL,
    name VARCHAR(200) NOT NULL,
    resource VARCHAR(50) NOT NULL,
    action VARCHAR(20) NOT NULL,
    parent_code VARCHAR(100),
    description TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_permissions_resource ON permissions(resource);
CREATE INDEX idx_permissions_parent ON permissions(parent_code);

-- Role-Permission mapping
CREATE TABLE role_permissions (
    role_id INTEGER REFERENCES roles(id) ON DELETE CASCADE,
    permission_id INTEGER REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE INDEX idx_role_permissions_role ON role_permissions(role_id);

-- Insert default roles with menu permissions
INSERT INTO roles (code, name, description, menu_codes, is_system) VALUES
('admin', '系统管理员', 'Full system administrator with all permissions',
 ARRAY['menu:dashboard', 'menu:departments', 'menu:employees', 'menu:projects', 'menu:allocation', 'menu:hr', 'menu:reports', 'menu:settings', 'menu:users'],
 true),
('manager', '部门经理', 'Department manager with project and allocation access',
 ARRAY['menu:dashboard', 'menu:departments', 'menu:employees', 'menu:projects', 'menu:allocation', 'menu:reports'],
 true),
('hr', 'HR人员', 'HR department member with employee and recruitment access',
 ARRAY['menu:dashboard', 'menu:employees', 'menu:hr', 'menu:reports'],
 true),
('employee', '普通员工', 'Regular employee with limited access',
 ARRAY['menu:dashboard', 'menu:allocation'],
 true),
('project_manager', '项目经理', 'Project manager with project focus',
 ARRAY['menu:dashboard', 'menu:projects', 'menu:allocation', 'menu:reports'],
 true);

-- Insert default permissions (for future button-level use)
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
-- Menu permissions
('menu:dashboard', 'Dashboard菜单', 'menu', 'dashboard', NULL),
('menu:departments', '部门管理菜单', 'menu', 'departments', NULL),
('menu:employees', '员工管理菜单', 'menu', 'employees', NULL),
('menu:projects', '项目管理菜单', 'menu', 'projects', NULL),
('menu:allocation', '人员分配菜单', 'menu', 'allocation', NULL),
('menu:hr', 'HR管理菜单', 'menu', 'hr', NULL),
('menu:reports', '报表中心菜单', 'menu', 'reports', NULL),
('menu:settings', '系统设置菜单', 'menu', 'settings', NULL),
('menu:users', '用户管理菜单', 'menu', 'users', NULL),
-- Employee permissions (button level)
('employee:view', '查看员工', 'employee', 'view', 'menu:employees'),
('employee:create', '创建员工', 'employee', 'create', 'employee:view'),
('employee:edit', '编辑员工', 'employee', 'edit', 'employee:view'),
('employee:delete', '删除员工', 'employee', 'delete', 'employee:view'),
('employee:export', '导出员工', 'employee', 'export', 'employee:view'),
-- Project permissions
('project:view', '查看项目', 'project', 'view', 'menu:projects'),
('project:create', '创建项目', 'project', 'create', 'project:view'),
('project:edit', '编辑项目', 'project', 'edit', 'project:view'),
('project:delete', '删除项目', 'project', 'delete', 'project:view'),
-- Allocation permissions
('allocation:view', '查看分配', 'allocation', 'view', 'menu:allocation'),
('allocation:edit', '编辑分配', 'allocation', 'edit', 'allocation:view'),
-- HR permissions
('hr:view', '查看招聘', 'hr', 'view', 'menu:hr'),
('hr:edit', '编辑招聘', 'hr', 'edit', 'hr:view');

-- Assign permissions to admin role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 'admin';

-- Assign permissions to manager role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'manager' AND p.code IN (
    'menu:dashboard', 'menu:departments', 'menu:employees', 'menu:projects', 'menu:allocation', 'menu:reports',
    'employee:view', 'employee:create', 'employee:edit', 'employee:export',
    'project:view', 'project:create', 'project:edit',
    'allocation:view', 'allocation:edit'
);

-- Assign permissions to hr role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'hr' AND p.code IN (
    'menu:dashboard', 'menu:employees', 'menu:hr', 'menu:reports',
    'employee:view', 'employee:create', 'employee:edit', 'employee:export',
    'hr:view', 'hr:edit'
);

-- Assign permissions to employee role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'employee' AND p.code IN (
    'menu:dashboard', 'menu:allocation',
    'allocation:view'
);

-- Assign permissions to project_manager role
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'project_manager' AND p.code IN (
    'menu:dashboard', 'menu:projects', 'menu:allocation', 'menu:reports',
    'project:view', 'project:edit',
    'allocation:view', 'allocation:edit'
);
