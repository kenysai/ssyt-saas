ALTER TABLE projects ALTER COLUMN bu_id DROP NOT NULL;

ALTER TABLE projects DROP CONSTRAINT projects_bu_id_fkey;
ALTER TABLE projects
    ADD CONSTRAINT projects_bu_id_fkey FOREIGN KEY (bu_id) REFERENCES departments(id) ON DELETE SET NULL;
