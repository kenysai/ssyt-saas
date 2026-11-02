-- Assets that are not ours: Didi's laptops, client-provided POS/kiosk devices, supplier-owned monitors.
-- They belong in the inventory so the person holding one is visible, but reports count company assets only.
ALTER TABLE assets ADD COLUMN IF NOT EXISTS ownership VARCHAR(20) NOT NULL DEFAULT 'company';
ALTER TABLE assets ADD COLUMN IF NOT EXISTS holder_name VARCHAR(100);

-- The person using an asset can be someone outside the employee table (supplier staff, XuZhou/remote staff,
-- resigned staff not yet back-filled). assigned_to stays empty for them and holder_name keeps the name.
COMMENT ON COLUMN assets.ownership IS 'company, didi, client, supplier';
COMMENT ON COLUMN assets.holder_name IS 'external holder, used when assigned_to is empty';

-- The status column is a plain VARCHAR: 'pending_retire' (待报废, awaiting the write-off) needs no DDL, it is
-- only a new value of assets.status.
COMMENT ON COLUMN assets.status IS 'in_stock, assigned, under_repair, pending_retire, retired';

CREATE INDEX IF NOT EXISTS idx_assets_ownership ON assets(ownership) WHERE deleted_at IS NULL;
