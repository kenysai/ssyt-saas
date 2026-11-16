#!/usr/bin/env bash
# Jenkins needs only Docker/Compose, Bash and OpenSSL; tools run in the runner image.
set -euo pipefail
cd "$(dirname "$0")/.."
. ./scripts/ci-retry.sh
for tool in docker openssl; do command -v "$tool" >/dev/null || { echo "Required CI tool missing: $tool" >&2; exit 1; }; done
docker compose version >/dev/null
# Do not load a previous deployment's .env from the Jenkins workspace.
export COMPOSE_ENV_FILES=/dev/null
export POSTGRES_USER=dgt_ci
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
project="dgt-ci-${BUILD_NUMBER:-$$}"
# One build, one project: every container is named after it, so two builds on the runner cannot collide. The
# database and the rate-limit counters are reached at localhost inside the shared namespace (see the compose file),
# which is why nothing is published on the host; the names are exported because the scripts exec into them.
export PG_CONTAINER="${project}-postgres"
export REDIS_CONTAINER="${project}-redis"
runner="${project}-runner"
artifacts=".local/ci-artifacts/${project}"
mkdir -p "$artifacts"
compose() { docker compose --env-file /dev/null -p "$project" -f docker-compose.test.yml "$@"; }
cleanup() {
  local status=$?
  trap - EXIT
  # Copy via Docker API: Jenkins workspace paths need not exist on the daemon host.
  docker cp "$runner:/workspace/frontend/test-results/." "$artifacts/test-results" 2>/dev/null || true
  docker cp "$runner:/workspace/frontend/playwright-report/." "$artifacts/playwright-report" 2>/dev/null || true
  docker cp "$runner:/workspace/.local/test-backend.log" "$artifacts/test-backend.log" 2>/dev/null || true
  docker logs "$runner" > "$artifacts/runner.log" 2>&1 || true
  compose down --volumes --remove-orphans || true
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
docker volume create dgt-ci-go-build-cache >/dev/null
ci_retry compose build runner
compose up -d --wait postgres redis
compose run --name "$runner" --no-deps runner
