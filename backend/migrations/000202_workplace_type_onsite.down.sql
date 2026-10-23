-- The old constraint knows two types: a workplace of the new type goes back to 'isv', the nearest of the two.
UPDATE workplaces SET type = 'isv' WHERE type = 'onsite';
ALTER TABLE workplaces DROP CONSTRAINT chk_workplaces_type;
ALTER TABLE workplaces
    ADD CONSTRAINT chk_workplaces_type CHECK (type IN ('own', 'isv'));
