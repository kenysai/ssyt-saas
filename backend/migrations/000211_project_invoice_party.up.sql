-- The entity an invoice is made out to belongs to the project, not to the client: one client can have several
-- billing entities, and different projects of that client are invoiced to different ones.
--
-- The entry stays in invoice_parties (the toolbox keeps the list) and a project points at it, so a name or an
-- address is written once and a correction shows up in both places. client_id only groups the list by customer.
ALTER TABLE invoice_parties ADD COLUMN client_id INTEGER REFERENCES clients(id) ON DELETE SET NULL;
CREATE INDEX idx_invoice_parties_client ON invoice_parties (client_id) WHERE deleted_at IS NULL;

ALTER TABLE projects ADD COLUMN invoice_party_id INTEGER REFERENCES invoice_parties(id) ON DELETE SET NULL;
CREATE INDEX idx_projects_invoice_party ON projects (invoice_party_id) WHERE deleted_at IS NULL;

-- An invoice is made out to the party of its project. Both are kept on the record so the history can be read by
-- project and a party that projects rely on cannot be dropped silently; the printed content stays the snapshot it
-- has always been.
ALTER TABLE invoices ADD COLUMN project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL;
ALTER TABLE invoices ADD COLUMN party_id INTEGER REFERENCES invoice_parties(id) ON DELETE SET NULL;
CREATE INDEX idx_invoices_project ON invoices (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX idx_invoices_party ON invoices (party_id) WHERE party_id IS NOT NULL;

-- Backfill: the party of an issued invoice is the entry with the same name and address it was printed to, the rule
-- the toolbox has always used. The project of an old invoice cannot be derived and stays empty.
UPDATE invoices i SET party_id = p.id
FROM invoice_parties p
WHERE i.party_id IS NULL
  AND p.deleted_at IS NULL
  AND lower(btrim(p.name)) = lower(btrim(i.content->'bill_to'->>'name'))
  AND btrim(p.address) = btrim(COALESCE(i.content->'bill_to'->>'address', ''));
