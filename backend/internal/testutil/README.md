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
| `TEST_REDIS_URL` | default `redis://localhost:6379/14` (DB 0 refused; DB 14 is FLUSHed by the harness) |
| E2E backend | port `38110` (`TEST_BACKEND_PORT`), `APP_ENV=development` => `Authorization: Bearer mock-dev-token` is admin; pid/log in `.local/test-backend.{pid,log}` |
| gating | build tag `integration` (+ `t.Skip` when `TEST_DATABASE_URL` is unset or DB/Redis unreachable; fails if migrations are not at the latest version) |

## Harness (`testutil.New(t)`)
- Resets business data before every test (`sql/reset.sql`: TRUNCATE ... CASCADE, default company 我司 restored, counter back to 1, `base_cities` emptied and refilled from the `*_base_cities_seed` migration) and re-seeds test roles/users (`sql/seed_rbac.sql`). Tests must run with `-p 1` (one shared DB).
- Identities: `testutil.Anonymous`, `testutil.Admin` (mock token), `testutil.User(id)` = real JWT (app JWTManager) + Redis session; seeded users `t-none` (no permission), `t-full` (all business permissions), `t-dept` (employee:view, department data scope), `t-dept-empty`; recruitment: `t-rec-a` / `t-rec-b` (recruit view+edit+offer, recruit data scope `own`), `t-rec-view` (recruit:view only), `t-rec-dept` (view+edit, recruit scope `department`). `env.CreateUser(t, id, employeeID, roleCodes...)` for ad-hoc users.
- HTTP: `env.Do(t, identity, method, path, body)`, `env.DoRaw(...)` for multipart; `Resp.Decode/Map`.
- Builders (direct SQL): `Department`, `DeptTree`, `Company`, `DefaultCompanyID`, `Workplace`, `Employee`, `Client`, `Project` (code "" = NULL), `Assignment`; `Exec`, `QueryInt`.
- `scripts/test-db.sh seed` additionally loads `sql/seed_fixtures.sql` (E2E fixtures: departments 公司总部>研发中心>平台组 + 产品中心, employees 张三/李四/王五, 示例客户/示例项目). Go tests do NOT load these (they build their own data).
