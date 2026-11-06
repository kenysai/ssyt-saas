-- 000228: drop three allocation tables that nothing reads or writes.
--
--   allocation_adjustments        -- replaced by settlement_adjustments (the settlement period carries the
--                                    difference a late change makes); the API that wrote it is gone with it.
--   monthly_allocation_snapshots  -- allocations are calculated on the fly from project_assignments, every
--                                    reader (reports, settlement, the allocation page) calls the calculator.
--   allocation_validation_runs    -- GET /allocations/anomalies computes the same answer live.
--
-- Production had 0 rows in all three. Migrations 000050 and 000055 read allocation_adjustments on the way up;
-- they run before this one, so a fresh database still replays the same history.

DROP TABLE IF EXISTS allocation_adjustments;
DROP TABLE IF EXISTS monthly_allocation_snapshots;
DROP TABLE IF EXISTS allocation_validation_runs;
