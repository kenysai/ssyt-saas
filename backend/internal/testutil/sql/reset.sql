SET client_min_messages = warning;
-- Wipes all business data (CASCADE also clears users/user_roles via employees FK) and
-- restores the default company. Roles/permissions/role_permissions (from migrations) are kept.
TRUNCATE TABLE employees, employee_postings, workplaces, base_cities, assignment_change_logs, departments, clients, projects, recruit_project_teams, job_vacancies, candidates, users,
  wecom_sync_records, wecom_sync_pending_changes, monthly_allocation_snapshots,
  allocation_validation_runs, auth_audit_log, audit_events, invoices, invoice_parties, invoice_sellers,
  resume_import_tasks, resume_archive, resume_archive_batches, recruit_report_insights, recruit_report_insight_locks, recruit_settings,
  internal_rate_cards, settlement_periods, settlement_lines
  RESTART IDENTITY CASCADE;
DELETE FROM companies WHERE name <> '我司';
UPDATE companies SET employee_no_prefix='SS', employee_no_width=5, employee_no_next=1,
  is_wecom_synced=TRUE, deleted_at=NULL, display_name='我司', hr_phone='', is_active=TRUE,
  is_default=TRUE, version=1 WHERE name='我司';
DELETE FROM position_configs WHERE name LIKE 'test-%';
UPDATE companies SET offer_payroll_bank='', offer_internship_clause='', offer_valid_days=NULL, offer_documents='' WHERE name='我司';
