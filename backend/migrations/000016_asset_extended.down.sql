DROP TRIGGER IF EXISTS trg_asset_no ON assets;
DROP FUNCTION IF EXISTS generate_asset_no();
DROP INDEX IF EXISTS idx_assets_asset_no;

ALTER TABLE asset_lifecycle_events
    DROP COLUMN IF EXISTS assign_type,
    DROP COLUMN IF EXISTS borrow_due_date,
    DROP COLUMN IF EXISTS outbound_reason;

ALTER TABLE assets
    DROP COLUMN IF EXISTS asset_no,
    DROP COLUMN IF EXISTS category_id,
    DROP COLUMN IF EXISTS unit,
    DROP COLUMN IF EXISTS quantity,
    DROP COLUMN IF EXISTS department_id,
    DROP COLUMN IF EXISTS manager_id,
    DROP COLUMN IF EXISTS purchase_channel,
    DROP COLUMN IF EXISTS location;

DROP TABLE IF EXISTS asset_categories;
