-- 000225: what a man-month of a level is worth, and who may say so.
--
-- Internal settlement multiplies a person's man-months by the monthly rate of their level in that month, so the rate
-- is money with a history: a closed month must keep the rate it was closed with, and a change of price must not
-- rewrite the months before it. The table is therefore append-only - a row starts a price on a date and the next row
-- of the same level ends it. The price of a month is the newest row of that level whose valid_from is on or before
-- the first day of the month.
--
-- Rows are never updated or deleted by the application; there is no endpoint for either. Nothing is seeded: the
-- rates are the company's, entered by whoever holds settlement:manage.

CREATE TABLE internal_rate_cards (
    id           SERIAL PRIMARY KEY,
    base_level   VARCHAR(20)   NOT NULL,
    monthly_rate NUMERIC(12,2) NOT NULL,
    valid_from   DATE          NOT NULL,
    created_by   VARCHAR(100)  NOT NULL DEFAULT '',
    created_at   TIMESTAMP     NOT NULL DEFAULT NOW(),
    CONSTRAINT internal_rate_cards_rate_positive CHECK (monthly_rate > 0),
    -- one price per level per day: two rows on the same day would make "the price of that month" ambiguous
    CONSTRAINT internal_rate_cards_one_per_day UNIQUE (base_level, valid_from)
);

CREATE INDEX idx_internal_rate_cards_level_from ON internal_rate_cards (base_level, valid_from DESC);

COMMENT ON TABLE internal_rate_cards IS '职级月单价，只增不改；当月单价 = 该职级 valid_from <= 月初 的最新一条';
COMMENT ON COLUMN internal_rate_cards.base_level IS 'intern/junior/mid/senior/staff/expert，与 employees.base_level 同值';

-- Two permissions: reading a settlement and managing it (the rates, and later the closing) are different jobs. The
-- BU leaders read their own BU's lines, the finance director keeps the prices and closes the month.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('settlement:view', '查看内部结算', 'settlement', 'view', 'menu:reports'),
    ('settlement:manage', '管理内部结算', 'settlement', 'manage', 'settlement:view')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code IN ('finance', 'admin') AND p.code IN ('settlement:view', 'settlement:manage')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'bu_leader' AND p.code = 'settlement:view'
ON CONFLICT DO NOTHING;

-- The rate card lives under the system settings, which finance could not open until now: it is the finance director
-- who keeps the prices. Nothing else in that page applies to them, so the page only adds one entry for them.
UPDATE roles
SET menu_codes = menu_codes || ARRAY['menu:system-settings']
WHERE code = 'finance' AND NOT ('menu:system-settings' = ANY (menu_codes));
