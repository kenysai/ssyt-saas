DROP INDEX IF EXISTS idx_assets_ownership;
ALTER TABLE assets DROP COLUMN IF EXISTS holder_name;
ALTER TABLE assets DROP COLUMN IF EXISTS ownership;
