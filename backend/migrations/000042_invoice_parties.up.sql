-- The customers invoices are issued to, kept so they can be picked instead of typed again. A customer can have
-- several legal entities, each with its own name and address, so an entry here is an entity and is not tied to a
-- client. The same name at another address is another entry (a branch).
CREATE TABLE invoice_parties (
    id           SERIAL PRIMARY KEY,
    name         VARCHAR(255) NOT NULL,
    address      TEXT NOT NULL DEFAULT '',          -- one line per line, the tax code usually among them
    note         VARCHAR(255) NOT NULL DEFAULT '',  -- to tell entries apart, e.g. "Vietnam entity"
    use_count    INTEGER NOT NULL DEFAULT 0,
    last_used_at TIMESTAMP NULL,
    created_by   VARCHAR(64) NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMP NULL
);
-- The same name and address, ignoring case and surrounding spaces, is one entry.
CREATE UNIQUE INDEX uq_invoice_parties_name_address
    ON invoice_parties (lower(btrim(name)), btrim(address)) WHERE deleted_at IS NULL;

-- Whoever can issue invoices can add and change entries; deleting one is for finance and administrators.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('invoice:manage-parties', '删除常用抬头', 'invoice', 'manage-parties', 'invoice:view')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code IN ('admin', 'finance') AND p.code = 'invoice:manage-parties'
ON CONFLICT DO NOTHING;

-- Start with the customers already invoiced, once: each distinct name and address, with how often and when
-- it was last used. (Later ones are added as invoices are issued.)
INSERT INTO invoice_parties (name, address, use_count, last_used_at, created_by)
SELECT (array_agg(btrim(content->'bill_to'->>'name') ORDER BY created_at DESC))[1],  -- the latest spelling
       btrim(COALESCE(content->'bill_to'->>'address', '')),
       count(*), max(created_at), 'system'
FROM invoices
WHERE btrim(COALESCE(content->'bill_to'->>'name', '')) <> ''
GROUP BY lower(btrim(content->'bill_to'->>'name')), btrim(COALESCE(content->'bill_to'->>'address', ''))
ON CONFLICT DO NOTHING;
