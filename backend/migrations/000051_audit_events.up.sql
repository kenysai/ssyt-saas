-- 000051: system-wide audit trail (who signed in, who looked at what, who changed what, who exported what).
--
-- One row per event, written by the application (see internal/pkg/audit). The table is append-only and
-- partitioned by month: retention is DROP of an old partition (O(1), no bloat, and no DELETE for the
-- append-only trigger to fight), and every query carries a time range so partition pruning works.
-- There are deliberately no foreign keys: the trail must survive a user, employee or role being deleted, the
-- development mock user ('dev_user') has no users row, and anonymous requests have no user at all.
--
-- PostgreSQL 15 does not support GENERATED ... AS IDENTITY on a partitioned table, so the id comes from an
-- explicit sequence; the primary key of a partitioned table must contain the partition key.
CREATE SEQUENCE audit_events_id_seq;

CREATE TABLE audit_events (
    id           BIGINT       NOT NULL DEFAULT nextval('audit_events_id_seq'),
    occurred_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),   -- when the request started (application clock)
    category     VARCHAR(12)  NOT NULL CHECK (category IN ('auth', 'security', 'write', 'export', 'read')),
    action       VARCHAR(50)  NOT NULL,                 -- login, login_failed, logout, view, list, create, update, delete, import, export, ...
    outcome      VARCHAR(10)  NOT NULL CHECK (outcome IN ('success', 'failure', 'denied', 'error')),
    user_id      VARCHAR(100),                          -- NULL = anonymous
    user_name    VARCHAR(100),                          -- display name at the time
    employee_id  INTEGER,
    roles        TEXT[]       NOT NULL DEFAULT '{}',    -- role codes at the time
    data_scope   VARCHAR(12),
    ip           INET,
    user_agent   VARCHAR(255),
    request_id   VARCHAR(32),                           -- also returned to the client as X-Request-ID
    method       VARCHAR(7),
    route        VARCHAR(200),                          -- the route pattern, e.g. /api/employees/:id
    path         VARCHAR(500),                          -- the concrete path, secret parameters redacted
    query        VARCHAR(1000),                         -- redacted
    resource     VARCHAR(100),                          -- employees, candidates/trash, ...
    resource_id  VARCHAR(100),
    status       SMALLINT,
    duration_ms  INTEGER,
    repeat_count INTEGER      NOT NULL DEFAULT 1,       -- identical reads inside one minute are stored once
    summary      VARCHAR(300),
    details      JSONB,                                 -- at most 4 KB, redacted; never passwords, tokens or bodies
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

ALTER SEQUENCE audit_events_id_seq OWNED BY audit_events.id;

-- Safety net: an insert must never fail for lack of a partition. It is normally empty.
CREATE TABLE audit_events_default PARTITION OF audit_events DEFAULT;

-- Monthly partitions from the month of the oldest legacy row (or now) up to two months ahead. Bounds are UTC; the
-- application's partition maintainer uses the same convention and keeps creating the following months.
DO $$
DECLARE
    m date := date_trunc('month', LEAST(now(), COALESCE((SELECT min(created_at) FROM auth_audit_log), now())))::date;
    e date := (date_trunc('month', now()) + interval '3 months')::date;
BEGIN
    WHILE m < e LOOP
        EXECUTE format('CREATE TABLE audit_events_%s PARTITION OF audit_events FOR VALUES FROM (%L) TO (%L)',
            to_char(m, 'YYYYMM'), m::text || ' 00:00:00+00', (m + interval '1 month')::date::text || ' 00:00:00+00');
        m := (m + interval '1 month')::date;
    END LOOP;
END $$;

CREATE INDEX idx_audit_time     ON audit_events (occurred_at DESC, id DESC);
CREATE INDEX idx_audit_user     ON audit_events (user_id, occurred_at DESC) WHERE user_id IS NOT NULL;
CREATE INDEX idx_audit_resource ON audit_events (resource, resource_id, occurred_at DESC);
CREATE INDEX idx_audit_action   ON audit_events (action, occurred_at DESC);
CREATE INDEX idx_audit_bad      ON audit_events (outcome, occurred_at DESC) WHERE outcome <> 'success';
CREATE INDEX idx_audit_ip       ON audit_events (ip, occurred_at DESC) WHERE ip IS NOT NULL;

-- Append-only guard. It stops application bugs, slips and injected UPDATE/DELETE statements. It cannot stop
-- someone who holds the database owner's credentials (they can drop the trigger); that needs a separate
-- database role or an external write-once store and is out of scope. DROP/DETACH of a partition is DDL and
-- is not blocked: that is how retention works. TRUNCATE does not fire row triggers (the test harness relies on it).
CREATE FUNCTION audit_events_append_only() RETURNS trigger LANGUAGE plpgsql AS
$$ BEGIN RAISE EXCEPTION 'audit_events is append-only'; END $$;

CREATE TRIGGER trg_audit_events_append_only
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('audit:view', '查看审计日志', 'audit', 'view', 'menu:system-settings')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin' AND p.code = 'audit:view'
ON CONFLICT DO NOTHING;

-- ==== backfill ====
-- The older authentication trail (invitations, first administrator, revoked passkeys) joins the new view once.
-- auth_audit_log itself stays: it is written inside the business transaction and admin-recover relies on it.
INSERT INTO audit_events (occurred_at, category, action, outcome, user_id, resource, resource_id, summary, details)
SELECT created_at, 'security', event, 'success', actor, 'users', target_user_id, 'migrated from auth_audit_log', detail
FROM auth_audit_log
ORDER BY id;
