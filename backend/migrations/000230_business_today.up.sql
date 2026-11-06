-- 000230: the business day (Asia/Shanghai) as a SQL function.
--
-- The database session runs in UTC. Between 00:00 and 08:00 Beijing time CURRENT_DATE is still yesterday,
-- which matters for every "employed today" count. Several report queries compare rows with today without
-- binding a parameter, so the day lives in one function instead of being copied into each query.
-- STABLE (not IMMUTABLE): the value depends on the transaction clock, and that is the point.
CREATE OR REPLACE FUNCTION business_today() RETURNS date
LANGUAGE sql STABLE PARALLEL SAFE AS $$
    SELECT (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai')::date
$$;
