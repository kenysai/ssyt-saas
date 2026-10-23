-- A third workplace type: 'onsite' (驻场), a place at a client's site where our staff work.
ALTER TABLE workplaces DROP CONSTRAINT chk_workplaces_type;
ALTER TABLE workplaces
    ADD CONSTRAINT chk_workplaces_type CHECK (type IN ('own', 'isv', 'onsite'));
