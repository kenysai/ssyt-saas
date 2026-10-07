ALTER TABLE projects
    DROP COLUMN IF EXISTS client_owner_name,
    DROP COLUMN IF EXISTS client_owner_phone;
