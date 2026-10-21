# testutil — backend integration-test harness

Real gin engine (built via `app.Bootstrap`), real SQL, separate database `dgt_saas_test`
(never the dev DB `dgt_saas`).

## Setup / run
```
make test-db        # scripts/test-db.sh create + migrate + seed   (needs docker container dgt-postgres, `migrate` CLI)
make test-api       # go test -tags integration -p 1 ./internal/apitest/...
make test           # unit tests only; integration tests are NOT compiled (build tag) so no DB is needed
scripts/test-db.sh reset            # drop + create + migrate + seed
scripts/test-backend.sh up|down     # real backend binary for E2E on http://localhost:38110
```

## Interface
| item | value |
|---|---|
| `TEST_DATABASE_URL` | `postgres://$POSTGRES_USER:$POSTGRES_PASSWORD@localhost:5433/dgt_saas_test?sslmode=disable` (`scripts/test-db.sh url`) |
| `TEST_REDIS_URL` | default `redis://localhost:6379/14` (DB 0 refused; DB 14 is FLUSHed by the harness); required when `TEST_ENV_SLOT` is not 0 (`make test-api` passes it) |
| E2E backend | port `38110` (`TEST_BACKEND_PORT`), `APP_ENV=development` => `Authorization: Bearer mock-dev-token` is admin; pid/log in `.local/test-backend.{pid,log}` |
| test slots | `TEST_ENV_SLOT=0..5` (default 0 = the values above): slot N uses `dgt_saas_test_N`, backend `38110+N`, Vite `35273+N`, Redis DB `14-N`, files under `.local/test-slot-N/`; `scripts/test-slot.sh` prints them. See `.claude/rules/testing.md` |
| gating | build tag `integration` (+ `t.Skip` when `TEST_DATABASE_URL` is unset or DB/Redis unreachable; fails if migrations are not at the latest version) |

## Harness (`testutil.New(t)`)
- Resets business data before every test (`sql/reset.sql`: TRUNCATE ... CASCADE, default company 我司 restored, counter back to 1, `base_cities` emptied and refilled from the `*_base_cities_seed` migration) and re-seeds test roles/users (`sql/seed_rbac.sql`). Tests must run with `-p 1` (one shared DB).
- Identities: `testutil.Anonymous`, `testutil.Admin` (mock token), `testutil.User(id)` = real JWT (app JWTManager) + Redis session; seeded users `t-none` (no permission), `t-full` (all business permissions), `t-dept` (employee:view, department data scope), `t-dept-empty`; recruitment: `t-rec-a` / `t-rec-b` (recruit view+edit+offer, recruit data scope `own`), `t-rec-view` (recruit:view only), `t-rec-dept` (view+edit, recruit scope `department`); audit: `t-audit` (`audit:view` only). `env.CreateUser(t, id, employeeID, roleCodes...)` for ad-hoc users.
- HTTP: `env.Do(t, identity, method, path, body)`, `env.DoHeader(...)` (extra request headers such as User-Agent), `env.DoRaw(...)` for multipart; `Resp.Decode/Map`.
- Builders (direct SQL): `Department`, `DeptTree`, `Company`, `DefaultCompanyID`, `Workplace`, `Employee`, `Client`, `Project` (code "" = NULL), `Assignment`; `Exec`, `QueryInt`.
- `scripts/test-db.sh seed` additionally loads `sql/seed_fixtures.sql` (E2E fixtures: departments 公司总部>研发中心>平台组 + 产品中心, employees 张三/李四/王五, 示例客户/示例项目). Go tests do NOT load these (they build their own data).

## Audit trail in tests
Every request through `env.Do` is audited like in production (middleware active), so `audit_events` fills as tests run; `Reset` flushes the recorder and then truncates the table.
- Count assertions must only look at business tables (never `audit_events`) unless the test is about auditing.
- Sign-ins, security writes (users/roles/admin) and exports are written synchronously: they can be read right away. Everything else (reads, ordinary writes, token refresh) is batched: call `env.AuditFlush(t)` before reading `audit_events`.
- Requests by nobody signed in that fail (forged tokens, failed sign-ins) are merged per address/method/route and bounded: only the first 20 per address and window are written synchronously, the rest are merged and need a flush. Every test comes from the same address; `AuditFlush` (and so `Reset`) closes the window.
- `env.Audit` is the app's `*audit.Recorder`: `SwapSink` injects a failing or stalled database, `Stats()` exposes the counters. Restore the sink (defer) when you swap it.
- `apitest/audit_helpers_test.go` has `auditRows`/`auditRowsNow`/`auditOne` and `passwordUser`; `audit_viewer_test.go` has `seedAudit` for inserting known rows.
