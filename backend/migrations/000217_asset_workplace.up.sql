-- An asset is not "stored somewhere" on its own: it sits at one of our workplaces. assets.location was free text
-- (mostly a bare city name), so it could not be joined, filtered or kept in step with the workplace list.
ALTER TABLE assets ADD COLUMN IF NOT EXISTS workplace_id INTEGER REFERENCES workplaces(id) ON DELETE SET NULL;

-- Backfill only where the city names exactly one active workplace: 无锡/徐州/西安/上海/常州. 杭州 and 北京 have
-- several active workplaces and "上海办公室" is not a city, so those rows stay empty and are filled in by hand.
UPDATE assets a
SET workplace_id = w.id
FROM workplaces w
WHERE a.workplace_id IS NULL
  AND a.location IS NOT NULL
  AND w.is_active
  AND btrim(split_part(w.name, '-', 1)) = btrim(a.location)
  AND (SELECT count(*) FROM workplaces w2
       WHERE w2.is_active AND btrim(split_part(w2.name, '-', 1)) = btrim(a.location)) = 1;

CREATE INDEX IF NOT EXISTS idx_assets_workplace ON assets(workplace_id) WHERE deleted_at IS NULL;

ALTER TABLE assets DROP COLUMN IF EXISTS location;
