SET client_min_messages = warning;
-- Wipes all business data (CASCADE also clears users/user_roles via employees FK) and
-- restores the default company. Roles/permissions/role_permissions (from migrations) are kept.
TRUNCATE TABLE employees, departments, clients, projects, jobs, candidates, users,
  wecom_sync_records, wecom_sync_pending_changes, monthly_allocation_snapshots,
  allocation_validation_runs, written_exams, auth_audit_log, invoices, invoice_parties, invoice_sellers
  RESTART IDENTITY CASCADE;
DELETE FROM companies WHERE name <> '我司';
UPDATE companies SET employee_no_prefix='SS', employee_no_width=5, employee_no_next=1,
  is_wecom_synced=TRUE, deleted_at=NULL WHERE name='我司';
DELETE FROM position_configs WHERE name LIKE 'test-%';
