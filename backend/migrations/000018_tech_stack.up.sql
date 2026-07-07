-- Tech stack dictionary table (similar to position_configs)
CREATE TABLE IF NOT EXISTS tech_stack_configs (
    id         SERIAL PRIMARY KEY,
    name       VARCHAR(100) NOT NULL UNIQUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

-- Seed common tech stacks
INSERT INTO tech_stack_configs (name, sort_order) VALUES
    ('Java', 1),
    ('Go', 2),
    ('Python', 3),
    ('PHP', 4),
    ('JavaScript', 5),
    ('TypeScript', 6),
    ('React', 7),
    ('Vue', 8),
    ('Node.js', 9),
    ('MySQL', 10),
    ('PostgreSQL', 11),
    ('Redis', 12),
    ('Docker', 13),
    ('Kubernetes', 14)
ON CONFLICT (name) DO NOTHING;

-- Add tech_stack column to employees (array of stack names)
ALTER TABLE employees ADD COLUMN IF NOT EXISTS tech_stack TEXT[] NOT NULL DEFAULT '{}';
