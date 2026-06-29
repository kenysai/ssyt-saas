-- Asset categories (configurable, maintained in system settings)
CREATE TABLE IF NOT EXISTS asset_categories (
    id         SERIAL PRIMARY KEY,
    name       VARCHAR(100) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Extend assets table
ALTER TABLE assets
    ADD COLUMN IF NOT EXISTS asset_no         VARCHAR(50),
    ADD COLUMN IF NOT EXISTS category_id      INTEGER REFERENCES asset_categories(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS unit             VARCHAR(20) NOT NULL DEFAULT '台',
    ADD COLUMN IF NOT EXISTS quantity         INTEGER NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS department_id    INTEGER REFERENCES departments(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS manager_id       INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS purchase_channel VARCHAR(100),
    ADD COLUMN IF NOT EXISTS location         VARCHAR(200);

-- Auto-generate asset_no if not provided
CREATE OR REPLACE FUNCTION generate_asset_no() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.asset_no IS NULL OR NEW.asset_no = '' THEN
        NEW.asset_no := 'AST-' || TO_CHAR(NOW(), 'YYYY') || '-' ||
                        LPAD(NEW.id::TEXT, 4, '0');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_asset_no
    BEFORE INSERT ON assets
    FOR EACH ROW EXECUTE FUNCTION generate_asset_no();

-- asset_no unique index (excluding nulls just in case)
CREATE UNIQUE INDEX IF NOT EXISTS idx_assets_asset_no ON assets(asset_no) WHERE asset_no IS NOT NULL;

-- Extend lifecycle events
ALTER TABLE asset_lifecycle_events
    ADD COLUMN IF NOT EXISTS assign_type      VARCHAR(20),
    ADD COLUMN IF NOT EXISTS borrow_due_date  DATE,
    ADD COLUMN IF NOT EXISTS outbound_reason  VARCHAR(30);
