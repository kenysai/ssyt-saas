-- 000054: a backfilled join row carries the notes of the assignment as its remark, the way a live join row does
-- (allocation.logJoin: the notes, cut to 500 characters, none when empty), so "only with remarks" and the remark
-- search find old joins too. The backfill of 000050 left the remark empty and is not edited (it has already run on a
-- developer database); this completes the rows it wrote, on any database, whenever it ran.
-- The notes are taken from the row itself (after.notes, the notes the backfill saw), not from the assignment again.
-- Only backfilled join rows without a remark are touched, so running it again changes nothing. The table has no
-- trigger or rule against updates: rows are append-only for the API, not for a migration.
UPDATE assignment_change_logs
SET remark = left(after->>'notes', 500)
WHERE source = 'backfill' AND action = 'join' AND remark IS NULL AND COALESCE(after->>'notes', '') <> '';
