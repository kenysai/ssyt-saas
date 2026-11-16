#!/usr/bin/env bash
# Test database manager for DGT-SaaS API/E2E tests.
#
# Usage: scripts/test-db.sh create|migrate|seed|reset|url
#   create   CREATE DATABASE dgt_saas_test if missing (via `docker exec dgt-postgres psql`)
#   migrate  apply backend/migrations to the test DB (golang-migrate CLI `migrate`)
#   seed     load deterministic fixtures (backend/internal/testutil/sql/*.sql); idempotent (wipes business data first)
#   reset    drop + create + migrate + seed
#   url      print TEST_DATABASE_URL
#
# Interface:
#   TEST_DATABASE_URL  postgres://$POSTGRES_USER:$POSTGRES_PASSWORD@localhost:5433/dgt_saas_test?sslmode=disable
#   Credentials come from the environment or the root .env (POSTGRES_USER/POSTGRES_PASSWORD).
#   TEST_DB_NAME (default from TEST_ENV_SLOT: dgt_saas_test, dgt_saas_test_N; see scripts/test-slot.sh),
#   TEST_DB_PORT (default 5433), PG_CONTAINER (default dgt-postgres)
# It never touches the dev database (dgt_saas); refuses if TEST_DB_NAME equals POSTGRES_DB.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ "${TEST_SKIP_ROOT_ENV:-0}" != 1 ] && [ -f "$ROOT/.env" ]; then set -a; . "$ROOT/.env"; set +a; fi
: "${POSTGRES_USER:?POSTGRES_USER not set (root .env)}"
: "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD not set (root .env)}"
. "$ROOT/scripts/test-slot.sh"
DB="$TEST_DB_NAME"
PORT="${TEST_DB_PORT:-5433}"
CONTAINER="${PG_CONTAINER:-dgt-postgres}"
if [ "$DB" = "${POSTGRES_DB:-dgt_saas}" ]; then echo "refusing to operate on the dev database $DB" >&2; exit 1; fi
URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:${PORT}/${DB}?sslmode=disable"

psql_admin() { docker exec -i "$CONTAINER" psql -U "$POSTGRES_USER" -d postgres -v ON_ERROR_STOP=1 "$@"; }
psql_test()  { docker exec -i "$CONTAINER" psql -U "$POSTGRES_USER" -d "$DB" -v ON_ERROR_STOP=1 "$@"; }

cmd_create() {
  if [ "$(psql_admin -tAc "SELECT 1 FROM pg_database WHERE datname='$DB'")" != "1" ]; then
    psql_admin -c "CREATE DATABASE $DB"
  fi
  echo "database $DB ready"
}
cmd_migrate() {
  command -v migrate >/dev/null || { echo "golang-migrate CLI not found (brew install golang-migrate)" >&2; exit 1; }
  migrate -path "$ROOT/backend/migrations" -database "$URL" up
}
cmd_seed() {
  local d="$ROOT/backend/internal/testutil/sql"
  # base_cities is wiped by reset.sql and refilled from the migrations that seed it and link its names to the
  # dictionary (000241 is written to be replayed for exactly this), so the list never drifts
  cat "$d/reset.sql" "$ROOT"/backend/migrations/*_base_cities_seed.up.sql "$ROOT"/backend/migrations/*_base_cities_district.up.sql "$d/seed_rbac.sql" "$d/seed_fixtures.sql" | psql_test -q
  echo "seeded (departments 公司总部>研发中心>平台组 + 产品中心, employees 张三/李四/王五, 示例客户/示例项目; users t-none/t-full/t-dept/t-dept-empty)"
}
cmd_reset() {
  psql_admin -c "DROP DATABASE IF EXISTS $DB WITH (FORCE)"
  cmd_create; cmd_migrate; cmd_seed
}
case "${1:-}" in
  create) cmd_create ;; migrate) cmd_migrate ;; seed) cmd_seed ;; reset) cmd_reset ;;
  url) ;;
  *) sed -n 2,16p "$0"; exit 1 ;;
esac
if [ "${1:-}" = url ]; then echo "TEST_DATABASE_URL=$URL"; fi
