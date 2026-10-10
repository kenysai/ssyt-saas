-- Toolbox menu and the invoice generator: permissions, the 财务 role, seller profiles
-- (the company an invoice is issued from) and the issued invoices.

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('menu:tools',             '工具箱菜单',   'menu',    'tools',           NULL),
    ('invoice:view',           '查看发票',     'invoice', 'view',            'menu:tools'),
    ('invoice:create',         '开具发票',     'invoice', 'create',          'invoice:view'),
    ('invoice:void',           '作废发票',     'invoice', 'void',            'invoice:view'),
    ('invoice:manage-sellers', '管理开票主体', 'invoice', 'manage-sellers',  'invoice:view')
ON CONFLICT (code) DO NOTHING;

-- Finance staff: the dashboard and the toolbox.
INSERT INTO roles (code, name, description, menu_codes, is_system, data_scope) VALUES
    ('finance', '财务', 'Finance staff who issue invoices',
     ARRAY['menu:dashboard', 'menu:tools'], true, 'all')
ON CONFLICT (code) DO NOTHING;

UPDATE roles SET menu_codes = array_append(menu_codes, 'menu:tools')
WHERE code IN ('admin', 'project_manager') AND NOT ('menu:tools' = ANY(menu_codes));

-- admin and finance can do everything with invoices; project managers can issue and look
-- them up, but cannot void one or change the bank details printed on them.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code IN ('admin', 'finance')
  AND p.code IN ('menu:tools', 'invoice:view', 'invoice:create', 'invoice:void', 'invoice:manage-sellers')
ON CONFLICT DO NOTHING;

-- The dashboard's API checks menu:dashboard among the role's permissions, not in menu_codes, so a role
-- that shows the dashboard menu needs it here too or the page opens to a 403.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'finance' AND p.code = 'menu:dashboard'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'project_manager' AND p.code IN ('menu:tools', 'invoice:view', 'invoice:create')
ON CONFLICT DO NOTHING;

-- The company an invoice is issued from, with the payment details printed at the bottom.
CREATE TABLE invoice_sellers (
    id             SERIAL PRIMARY KEY,
    name           VARCHAR(255) NOT NULL,
    address        TEXT NOT NULL DEFAULT '',     -- one line per address line
    phone          VARCHAR(100) NOT NULL DEFAULT '',
    fax            VARCHAR(100) NOT NULL DEFAULT '',
    vat_number     VARCHAR(100) NOT NULL DEFAULT '',
    bank_name      VARCHAR(255) NOT NULL DEFAULT '',
    bank_address   TEXT NOT NULL DEFAULT '',
    bank_account   VARCHAR(100) NOT NULL DEFAULT '',
    account_name   VARCHAR(255) NOT NULL DEFAULT '',
    swift_code     VARCHAR(50) NOT NULL DEFAULT '',
    invoice_suffix VARCHAR(10) NOT NULL DEFAULT 'SH',  -- letters after the sequence in the invoice number
    is_default     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at     TIMESTAMP NULL
);
-- At most one default among the live sellers. No seller is created here: the company's own details
-- (and its bank account) are entered by hand in the tool.
CREATE UNIQUE INDEX uq_invoice_sellers_default ON invoice_sellers ((TRUE)) WHERE is_default AND deleted_at IS NULL;


-- An issued invoice is a record, never edited: content holds everything that was printed
-- (seller, customer, lines) as it was on the day, so changing or deleting a seller later
-- cannot change an invoice already sent. A wrong invoice is voided, and its number stays used.
CREATE TABLE invoices (
    id           SERIAL PRIMARY KEY,
    invoice_no   VARCHAR(40) NOT NULL UNIQUE,
    invoice_date DATE NOT NULL,
    seq          INTEGER NOT NULL,                 -- the day's running number inside invoice_no
    seller_id    INTEGER REFERENCES invoice_sellers(id),
    currency     VARCHAR(10) NOT NULL,
    subtotal     NUMERIC(18,2) NOT NULL,
    tax_amount   NUMERIC(18,2) NOT NULL,
    shipping     NUMERIC(18,2) NOT NULL,
    total        NUMERIC(18,2) NOT NULL,
    content      JSONB NOT NULL,
    status       VARCHAR(10) NOT NULL DEFAULT 'issued' CHECK (status IN ('issued', 'void')),
    void_reason  TEXT,
    voided_at    TIMESTAMP NULL,
    voided_by    VARCHAR(64),
    created_by   VARCHAR(64) NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE (invoice_date, seq)
);
CREATE INDEX idx_invoices_created_at ON invoices (created_at DESC);
