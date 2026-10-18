-- 000050 never wrote a remark on a backfilled join row: every such remark came from 000054.
UPDATE assignment_change_logs SET remark = NULL WHERE source = 'backfill' AND action = 'join';
