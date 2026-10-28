-- Drops the project's invoice party and the project / party an invoice was issued to. The printed content of every
-- invoice is untouched, so no invoice loses what it says it was made out to.
DROP INDEX IF EXISTS idx_invoices_party;
DROP INDEX IF EXISTS idx_invoices_project;
ALTER TABLE invoices DROP COLUMN IF EXISTS party_id;
ALTER TABLE invoices DROP COLUMN IF EXISTS project_id;

DROP INDEX IF EXISTS idx_projects_invoice_party;
ALTER TABLE projects DROP COLUMN IF EXISTS invoice_party_id;

DROP INDEX IF EXISTS idx_invoice_parties_client;
ALTER TABLE invoice_parties DROP COLUMN IF EXISTS client_id;
