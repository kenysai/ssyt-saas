ALTER TABLE assets ADD COLUMN IF NOT EXISTS location VARCHAR(200);

-- Only the city of the workplace can be restored; whatever the original text said beyond that is gone.
UPDATE assets a
SET location = btrim(split_part(w.name, '-', 1))
FROM workplaces w
WHERE w.id = a.workplace_id;

DROP INDEX IF EXISTS idx_assets_workplace;

ALTER TABLE assets DROP COLUMN IF EXISTS workplace_id;
