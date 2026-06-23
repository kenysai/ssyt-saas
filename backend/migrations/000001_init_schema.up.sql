-- Initial schema migration
-- This file is a placeholder for future table definitions

-- Departments table (Phase 2)
-- CREATE TABLE departments (
--     id SERIAL PRIMARY KEY,
--     name VARCHAR(255) NOT NULL,
--     parent_id INTEGER REFERENCES departments(id),
--     leader_id INTEGER,
--     created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
--     updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
--     deleted_at TIMESTAMP
-- );

-- Employees table (Phase 2)
-- CREATE TABLE employees (
--     id SERIAL PRIMARY KEY,
--     name VARCHAR(255) NOT NULL,
--     employee_no VARCHAR(50) UNIQUE NOT NULL,
--     email VARCHAR(255),
--     phone VARCHAR(50),
--     status VARCHAR(20) DEFAULT 'active',
--     created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
--     updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
--     deleted_at TIMESTAMP
-- );

-- Placeholder - no tables created yet
SELECT 1;