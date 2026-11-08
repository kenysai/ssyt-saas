#!/usr/bin/env bash
# Jenkins gate uses disposable infrastructure, never the production containers.
set -euo pipefail
cd "$(dirname "$0")/.."
for tool in docker go node npm migrate openssl; do command -v "$tool" >/dev/null || { echo "Required CI tool missing: $tool" >&2; exit 1; }; done
export TEST_SKIP_ROOT_ENV=1
export POSTGRES_USER=dgt_ci
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
export PG_CONTAINER=dgt-ci-postgres TEST_DB_PORT=15433
export TEST_REDIS_URL=redis://localhost:16379/14
export REDIS_CONTAINER=dgt-ci-redis # scripts/test-backend.sh clears the rate-limit counters through it
cleanup() {
  ./scripts/test-backend.sh down || true
  docker compose -p dgt-ci -f docker-compose.test.yml down --volumes || true
}
trap cleanup EXIT
docker compose -p dgt-ci -f docker-compose.test.yml up -d --wait
npm --prefix frontend ci
npm --prefix frontend audit --audit-level=moderate
(cd frontend && npx playwright install --with-deps chromium)
make test-all
