-- Customer-side contact for a project (free text, not linked to employees).
ALTER TABLE projects
    ADD COLUMN client_owner_name VARCHAR(100),
    ADD COLUMN client_owner_phone VARCHAR(50);
