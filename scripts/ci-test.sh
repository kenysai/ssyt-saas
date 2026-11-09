#!/usr/bin/env bash
# Jenkins needs only Docker/Compose, Bash and OpenSSL; tools run in the runner image.
set -euo pipefail
cd "$(dirname "$0")/.."
for tool in docker openssl; do command -v "$tool" >/dev/null || { echo "Required CI tool missing: $tool" >&2; exit 1; }; done
docker compose version >/dev/null
# Do not load a previous deployment's .env from the Jenkins workspace.
export COMPOSE_ENV_FILES=/dev/null
export POSTGRES_USER=dgt_ci
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
project="dgt-ci-${BUILD_NUMBER:-$$}"
export PG_CONTAINER="${project}-postgres"
compose() { docker compose --env-file /dev/null -p "$project" -f docker-compose.test.yml "$@"; }
cleanup() {
  local status=$?
  trap - EXIT
  compose down --volumes --remove-orphans || true
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
compose build runner
compose up -d --wait postgres redis
compose run --rm --no-deps runner
