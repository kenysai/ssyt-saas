-- 000055: read the stored times of the backfilled rows as UTC, explicitly.
-- The allocation tables keep their times in TIMESTAMP columns (no zone). The backend writes them from Go's time.Now(),
-- and pgx stores the wall clock of the server's zone: UTC in production (the alpine image sets no TZ). The backfill of
-- 000050 turned them into instants with ::timestamptz, i.e. in the time zone of the session that ran the migration;
-- that is only right when that session is UTC. This sets every backfilled row from its source time read as UTC,
-- whatever the session's zone. 000050 is not edited (it has already run on a developer database).
-- Rows are matched by backfill_key, so running it again changes nothing. A leave row is rebuilt from updated_at, which
-- a later withdrawal of the assignment overwrites: those rows (possible only where 000050 ran before this one, never
-- in a single migrate run) keep the time they have.
UPDATE assignment_change_logs l SET occurred_at = a.created_at AT TIME ZONE 'UTC'
FROM project_assignments a
WHERE l.source = 'backfill' AND l.backfill_key = 'a:' || a.id || ':join' AND a.created_at IS NOT NULL
  AND l.occurred_at IS DISTINCT FROM a.created_at AT TIME ZONE 'UTC';

UPDATE assignment_change_logs l SET occurred_at = a.updated_at AT TIME ZONE 'UTC'
FROM project_assignments a
WHERE l.source = 'backfill' AND l.backfill_key = 'a:' || a.id || ':leave' AND a.updated_at IS NOT NULL AND a.deleted_at IS NULL
  AND l.occurred_at IS DISTINCT FROM a.updated_at AT TIME ZONE 'UTC';

UPDATE assignment_change_logs l SET occurred_at = a.deleted_at AT TIME ZONE 'UTC'
FROM project_assignments a
WHERE l.source = 'backfill' AND l.backfill_key = 'a:' || a.id || ':withdraw' AND a.deleted_at IS NOT NULL
  AND l.occurred_at IS DISTINCT FROM a.deleted_at AT TIME ZONE 'UTC';

UPDATE assignment_change_logs l SET occurred_at = j.created_at AT TIME ZONE 'UTC'
FROM allocation_adjustments j
WHERE l.source = 'backfill' AND l.backfill_key = 'adj:' || j.id || ':create' AND j.created_at IS NOT NULL
  AND l.occurred_at IS DISTINCT FROM j.created_at AT TIME ZONE 'UTC';

UPDATE assignment_change_logs l SET occurred_at = j.approved_at AT TIME ZONE 'UTC'
FROM allocation_adjustments j
WHERE l.source = 'backfill' AND l.backfill_key = 'adj:' || j.id || ':approve' AND j.approved_at IS NOT NULL
  AND l.occurred_at IS DISTINCT FROM j.approved_at AT TIME ZONE 'UTC';
