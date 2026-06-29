CREATE TABLE assets (
    id SERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    serial_number VARCHAR(100) UNIQUE,
    asset_type VARCHAR(30) NOT NULL, -- laptop, desktop, monitor, phone, tablet, peripheral, server, other
    brand VARCHAR(100),
    model VARCHAR(100),
    purchase_date DATE,
    purchase_price DECIMAL(10,2),
    warranty_expiry DATE,
    status VARCHAR(20) NOT NULL DEFAULT 'in_stock', -- in_stock, assigned, under_repair, retired
    assigned_to INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    notes TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP NULL
);

CREATE TABLE asset_lifecycle_events (
    id SERIAL PRIMARY KEY,
    asset_id INTEGER NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    event_type VARCHAR(30) NOT NULL, -- inbound, assign, unassign, repair_start, repair_end, outbound
    employee_id INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    occurred_at TIMESTAMP NOT NULL DEFAULT NOW(),
    note TEXT,
    created_by VARCHAR(100),
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_assets_status ON assets(status) WHERE deleted_at IS NULL;
CREATE INDEX idx_assets_asset_type ON assets(asset_type) WHERE deleted_at IS NULL;
CREATE INDEX idx_assets_assigned_to ON assets(assigned_to) WHERE deleted_at IS NULL;
CREATE INDEX idx_asset_lifecycle_events_asset_id ON asset_lifecycle_events(asset_id);
CREATE INDEX idx_asset_lifecycle_events_occurred_at ON asset_lifecycle_events(occurred_at);
