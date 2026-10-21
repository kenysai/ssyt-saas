#!/usr/bin/env bash
# Start/stop the REAL backend against the test DB for E2E tests.
#
# Usage: scripts/test-backend.sh up|down
#   up    build backend, (re)start it on :38110 (env below) so it always matches the source, wait for GET /health
#   down  stop ONLY the pid in .local/test-backend.pid
#
# Interface (slot 0; TEST_ENV_SLOT=N shifts every value, see scripts/test-slot.sh):
#   Base URL:        http://localhost:38110  (TEST_BACKEND_PORT; slot N: 38110+N)
#   Auth:            "Authorization: Bearer mock-dev-token" => admin (APP_ENV=development)
#   Database:        TEST_DATABASE_URL (default: from scripts/test-db.sh url, i.e. dgt_saas_test on :5433)
#   Redis:           redis://localhost:6379/14  (TEST_REDIS_URL; slot N: DB 14-N)
#   WeCom/AI keys are overridden with dummies so the test backend can never call external services.
#   Files: .local/test-backend.pid, .local/test-backend.log, .local/test-backend-bin, .local/test-uploads,
#          .local/test-exports (report exports; the default <tmp>/dgt-report-exports is the dev backend's)
#          (slot N: under .local/test-slot-N/)
# Prereq: `scripts/test-db.sh reset` (or `make test-db`). Never touches port 38010.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
. "$ROOT/scripts/test-slot.sh"
LOCAL="$TEST_LOCAL_DIR"; mkdir -p "$LOCAL"
PIDFILE="$LOCAL/test-backend.pid"; LOG="$LOCAL/test-backend.log"
PORT="$TEST_BACKEND_PORT"
[ "$PORT" = "38010" ] && { echo "refusing port 38010 (dev backend)" >&2; exit 1; }

up() {
  # Always run the code as it is now: reusing a backend left over from before the last change makes
  # tests pass or fail against routes and rules that are not the ones in the source.
  if [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then echo "restarting the running test backend (pid $(cat "$PIDFILE"))"; down >/dev/null; fi
  local url="${TEST_DATABASE_URL:-$("$ROOT/scripts/test-db.sh" url | sed -n 's/^TEST_DATABASE_URL=//p')}"
  (cd "$ROOT/backend" && go build -o "$LOCAL/test-backend-bin" ./cmd/server)
  # NB: no `&&` before the backgrounded command, otherwise $! is the wrapper subshell, not the server
  cd "$ROOT/backend"
  env DATABASE_URL="$url" APP_ENV=development APP_PORT="$PORT" \
    REDIS_URL="$TEST_REDIS_URL" \
    JWT_SECRET_KEY="test-jwt-secret" CORS_ALLOWED_ORIGINS="*" \
    WECOM_CORP_ID=test-corp WECOM_SECRET=test-secret WECOM_AGENT_ID=1 WECOM_TOKEN= WECOM_ENCODING_AES_KEY= \
    AI_API_KEY= TYPESAFE_API_KEY= STORAGE_BASE_DIR="$LOCAL/test-uploads" REPORT_EXPORT_DIR="$LOCAL/test-exports" \
    nohup "$LOCAL/test-backend-bin" >"$LOG" 2>&1 &
  echo $! >"$PIDFILE"
  for _ in $(seq 1 60); do
    if curl -fsS "http://localhost:$PORT/health" >/dev/null 2>&1; then echo "test backend up: http://localhost:$PORT (pid $(cat "$PIDFILE"))"; return; fi
    kill -0 "$(cat "$PIDFILE")" 2>/dev/null || { echo "backend exited; see $LOG" >&2; tail -20 "$LOG" >&2; exit 1; }
    sleep 0.5
  done
  echo "timeout waiting for /health; see $LOG" >&2; exit 1
}
down() {
  if [ -f "$PIDFILE" ]; then
    kill "$(cat "$PIDFILE")" 2>/dev/null || true
    rm -f "$PIDFILE"; echo "test backend stopped"
  else echo "not running"; fi
}
case "${1:-}" in up) up ;; down) down ;; *) sed -n 2,17p "$0"; exit 1 ;; esac
