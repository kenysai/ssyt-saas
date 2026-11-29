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
#   Redis:           redis://localhost:6379/14  (TEST_REDIS_URL; slot N: DB 14-N). Its rate-limit counters
#                    ("ratelimit:*") are cleared by `up`: they outlive a run, and a suite that spends the 20 wrong
#                    guesses of the offer link would make a second run within the hour fail with 429 for no reason.
#                    REDIS_CONTAINER (default dgt-redis) is the container those counters are cleared through.
#   WeCom keys are overridden with dummies and WECOM_API_BASE_URL points at the fake address book
#   (backend/cmd/fakewecom) that `up` starts beside it on http://127.0.0.1:38160 (TEST_FAKE_WECOM_PORT; slot N: 38160+N),
#   so no E2E test reaches a real WeCom: scriptable from E2E specs through e2e/fake-wecom.ts.
#   TypeSafe is the fake TypeSafe program (backend/cmd/faketypesafe) that `up` starts beside it on http://127.0.0.1:38170
#   (TEST_FAKE_TS_PORT; slot N: 38170+N), with a made-up key: scriptable from E2E specs through e2e/fake-typesafe.ts.
#   The AI provider (AI_BASE_URL) is the fake AI program (backend/cmd/fakeai) that `up` starts beside it on
#   http://127.0.0.1:38190 (TEST_FAKE_AI_PORT; slot N: 38190+N): scriptable from E2E specs through e2e/fake-ai.ts.
#   Settlement: SETTLEMENT_LAUNCH_MONTH=2023-01 - the E2E settles a month of 2023, the only year no other spec's data
#   reaches (see settlement.spec.ts); production refuses closing months before 2026-11.
#   Files: .local/test-backend.pid, .local/test-backend.log, .local/test-backend-bin, .local/test-uploads,
#          .local/test-exports (report exports; the default <tmp>/dgt-report-exports is the dev backend's),
#          .local/test-fakeai.pid, .local/test-fakeai.log, .local/test-fakeai-bin,
#          .local/test-faketypesafe.pid, .local/test-faketypesafe.log, .local/test-faketypesafe-bin,
#          .local/test-fakewecom.pid, .local/test-fakewecom.log, .local/test-fakewecom-bin
#          (slot N: under .local/test-slot-N/)
# Prereq: `scripts/test-db.sh reset` (or `make test-db`). Never touches port 38010.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
. "$ROOT/scripts/test-slot.sh"
LOCAL="$TEST_LOCAL_DIR"; mkdir -p "$LOCAL"
PIDFILE="$LOCAL/test-backend.pid"; LOG="$LOCAL/test-backend.log"
PORT="$TEST_BACKEND_PORT"
AI_PIDFILE="$LOCAL/test-fakeai.pid"; AI_LOG="$LOCAL/test-fakeai.log"; AI_PORT="$TEST_FAKE_AI_PORT"
TS_PIDFILE="$LOCAL/test-faketypesafe.pid"; TS_LOG="$LOCAL/test-faketypesafe.log"; TS_PORT="$TEST_FAKE_TS_PORT"
WC_PIDFILE="$LOCAL/test-fakewecom.pid"; WC_LOG="$LOCAL/test-fakewecom.log"; WC_PORT="$TEST_FAKE_WECOM_PORT"
[ "$PORT" = "38010" ] && { echo "refusing port 38010 (dev backend)" >&2; exit 1; }

# A port that something answers on is taken by another process (another slot's backend, the dev backend, a stale
# test backend): waiting for /health there would take that process for ours and the tests would talk to it.
port_busy() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
require_free_port() {
  for _ in $(seq 1 20); do port_busy "$1" || return 0; sleep 0.25; done # a process stopped a moment ago may still hold it
  if port_busy "$1"; then
    echo "port $1 ($2) is already in use by another process; stop it, or pick another TEST_ENV_SLOT" >&2
    exit 1
  fi
}

# The fake AI is (re)started with the backend so that a leftover one never carries a script or a call log over.
start_fake_ai() {
  stop_pid "$AI_PIDFILE" >/dev/null
  nohup "$LOCAL/test-fakeai-bin" -addr "127.0.0.1:$AI_PORT" >"$AI_LOG" 2>&1 &
  echo $! >"$AI_PIDFILE"
  for _ in $(seq 1 40); do
    if curl -fsS "http://127.0.0.1:$AI_PORT/__fake/calls" >/dev/null 2>&1; then return; fi
    kill -0 "$(cat "$AI_PIDFILE")" 2>/dev/null || { echo "fake AI exited; see $AI_LOG" >&2; tail -20 "$AI_LOG" >&2; exit 1; }
    sleep 0.25
  done
  echo "timeout waiting for the fake AI on :$AI_PORT; see $AI_LOG" >&2; exit 1
}
# The fake TypeSafe is (re)started with the backend for the same reason.
start_fake_ts() {
  stop_pid "$TS_PIDFILE" >/dev/null
  nohup "$LOCAL/test-faketypesafe-bin" -addr "127.0.0.1:$TS_PORT" >"$TS_LOG" 2>&1 &
  echo $! >"$TS_PIDFILE"
  for _ in $(seq 1 40); do
    if curl -fsS "http://127.0.0.1:$TS_PORT/__fake/calls" >/dev/null 2>&1; then return; fi
    kill -0 "$(cat "$TS_PIDFILE")" 2>/dev/null || { echo "fake TypeSafe exited; see $TS_LOG" >&2; tail -20 "$TS_LOG" >&2; exit 1; }
    sleep 0.25
  done
  echo "timeout waiting for the fake TypeSafe on :$TS_PORT; see $TS_LOG" >&2; exit 1
}
# The fake WeCom address book is (re)started with the backend for the same reason.
start_fake_wecom() {
  stop_pid "$WC_PIDFILE" >/dev/null
  nohup "$LOCAL/test-fakewecom-bin" -addr "127.0.0.1:$WC_PORT" >"$WC_LOG" 2>&1 &
  echo $! >"$WC_PIDFILE"
  for _ in $(seq 1 40); do
    if curl -fsS "http://127.0.0.1:$WC_PORT/__fake/state" >/dev/null 2>&1; then return; fi
    kill -0 "$(cat "$WC_PIDFILE")" 2>/dev/null || { echo "fake WeCom exited; see $WC_LOG" >&2; tail -20 "$WC_LOG" >&2; exit 1; }
    sleep 0.25
  done
  echo "timeout waiting for the fake WeCom on :$WC_PORT; see $WC_LOG" >&2; exit 1
}
# stop ONLY the process whose pid this script wrote
stop_pid() { if [ -f "$1" ]; then kill "$(cat "$1")" 2>/dev/null || true; rm -f "$1"; fi; }

# The per-address counters of the public links live in Redis and outlive a run: the offer link allows 20 wrong
# guesses per address per hour, the exam link its own, and every run of the suite from one address spends some. A
# second run within the hour would then fail with 429 only because enough tests ran before it - the same reason the
# API tests clear the counters between tests (testutil.New, see TestRateLimitCountersDoNotLeakBetweenTests).
clear_rate_limits() {
  local container="${REDIS_CONTAINER:-dgt-redis}" db key keys=()
  db="$(sed -n 's#^redis[s]*://[^/]*/\([0-9][0-9]*\)$#\1#p' <<<"$TEST_REDIS_URL")"
  while IFS= read -r key; do keys+=("$key"); done < <(docker exec "$container" redis-cli -n "${db:-14}" --scan --pattern 'ratelimit:*' 2>/dev/null || true)
  if [ "${#keys[@]}" -eq 0 ] || [ -z "${keys[0]}" ]; then echo "rate-limit counters: none"; return; fi
  docker exec "$container" redis-cli -n "${db:-14}" del "${keys[@]}" >/dev/null
  echo "rate-limit counters cleared (${#keys[@]} keys)"
}

up() {
  # Always run the code as it is now: reusing a backend left over from before the last change makes
  # tests pass or fail against routes and rules that are not the ones in the source.
  if [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then echo "restarting the running test backend (pid $(cat "$PIDFILE"))"; down >/dev/null; fi
  # (our own earlier processes were stopped above; whatever still answers on these ports is not ours)
  require_free_port "$PORT" "the test backend"
  require_free_port "$AI_PORT" "the fake AI"
  require_free_port "$TS_PORT" "the fake TypeSafe"
  require_free_port "$WC_PORT" "the fake WeCom"
  local url="${TEST_DATABASE_URL:-$("$ROOT/scripts/test-db.sh" url | sed -n 's/^TEST_DATABASE_URL=//p')}"
  (cd "$ROOT/backend" && go build -o "$LOCAL/test-backend-bin" ./cmd/server && go build -o "$LOCAL/test-fakeai-bin" ./cmd/fakeai && go build -o "$LOCAL/test-faketypesafe-bin" ./cmd/faketypesafe && go build -o "$LOCAL/test-fakewecom-bin" ./cmd/fakewecom)
  start_fake_ai
  start_fake_ts
  start_fake_wecom
  # NB: no `&&` before the backgrounded command, otherwise $! is the wrapper subshell, not the server
  cd "$ROOT/backend"
  env DATABASE_URL="$url" APP_ENV=development APP_PORT="$PORT" \
    REDIS_URL="$TEST_REDIS_URL" \
    JWT_SECRET_KEY="test-jwt-secret" CORS_ALLOWED_ORIGINS="*" \
    WECOM_CORP_ID=test-corp WECOM_SECRET=test-secret WECOM_CONTACTS_SECRET=test-contact-secret WECOM_AGENT_ID=1 WECOM_TOKEN= WECOM_ENCODING_AES_KEY= \
    WECOM_API_BASE_URL="http://127.0.0.1:$WC_PORT" \
    AI_API_KEY=fake-ai-key AI_BASE_URL="http://127.0.0.1:$AI_PORT" AI_MODEL=fake-model TYPESAFE_API_KEY=fake-ts-key TYPESAFE_BASE_URL="http://127.0.0.1:$TS_PORT/v1" TYPESAFE_MODEL=fake-model STORAGE_BASE_DIR="$LOCAL/test-uploads" REPORT_EXPORT_DIR="$LOCAL/test-exports" \
    SETTLEMENT_LAUNCH_MONTH=2023-01 \
    nohup "$LOCAL/test-backend-bin" >"$LOG" 2>&1 &
  echo $! >"$PIDFILE"
  for _ in $(seq 1 60); do
    if curl -fsS "http://localhost:$PORT/health" >/dev/null 2>&1; then echo "test backend up: http://localhost:$PORT (pid $(cat "$PIDFILE"))"; clear_rate_limits; return; fi
    kill -0 "$(cat "$PIDFILE")" 2>/dev/null || { echo "backend exited; see $LOG" >&2; tail -20 "$LOG" >&2; exit 1; }
    sleep 0.5
  done
  echo "timeout waiting for /health; see $LOG" >&2; exit 1
}
down() {
  stop_pid "$AI_PIDFILE"
  stop_pid "$TS_PIDFILE"
  stop_pid "$WC_PIDFILE"
  if [ -f "$PIDFILE" ]; then
    kill "$(cat "$PIDFILE")" 2>/dev/null || true
    rm -f "$PIDFILE"; echo "test backend stopped"
  else echo "not running"; fi
}
case "${1:-}" in up) up ;; down) down ;; *) sed -n 2,31p "$0"; exit 1 ;; esac
