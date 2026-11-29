#!/usr/bin/env bash
# Test environment slots: several checkouts (e.g. git worktrees) can run `make test-all` at the same time, each in
# a slot of its own, without sharing a database, a port, a Redis DB or an output folder.
#
# Usage: TEST_ENV_SLOT=N scripts/test-slot.sh    print the slot's values as KEY=VALUE lines (exit 1 if refused)
#        . scripts/test-slot.sh                  (test-db.sh, test-backend.sh) export them
#
#   TEST_ENV_SLOT       0..5, default 0 = the historical defaults, unchanged
#   TEST_DB_NAME        dgt_saas_test (slot 0), dgt_saas_test_N
#   TEST_BACKEND_PORT   38110 + N                 test backend (scripts/test-backend.sh)
#   TEST_WEB_PORT       35273 + N                 Vite started by Playwright
#   TEST_FAKE_AI_PORT   38190 + N                 fake AI provider (backend/cmd/fakeai) the test backend's AI settings point at
#   TEST_FAKE_TS_PORT   38170 + N                 fake TypeSafe System One (backend/cmd/faketypesafe) the test backend's TYPESAFE_BASE_URL points at
#   TEST_FAKE_WECOM_PORT 38160 + N                fake WeCom address book (backend/cmd/fakewecom) the test backend's WECOM_API_BASE_URL points at
#   TEST_REDIS_URL      redis://localhost:6379/(14 - N), i.e. DBs 14..9 (the dev backend uses DB 0)
#   TEST_LOCAL_DIR      .local (slot 0), .local/test-slot-N: test backend pid/log/binary/uploads/report exports
#   TEST_OUTPUT_SUFFIX  "" (slot 0), -slot-N: frontend/test-results*, playwright-report*, e2e/.auth/admin*.json, Vite cache
# A TEST_DATABASE_URL already in the environment must name TEST_DB_NAME (the slot's database) or it is refused.
# An explicit TEST_DB_NAME / TEST_BACKEND_PORT / TEST_WEB_PORT / TEST_REDIS_URL still wins, but anything that would
# hit the dev stack (database dgt_saas, backend :38010, frontend :35173, the dev Redis DB) is refused.

_slot_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
_slot_refuse() { echo "test-slot: $*" >&2; exit 1; }
# the dev stack's own values: from the environment if set, else the root .env (not sourced: only these two keys)
_slot_env() { if [ -f "$_slot_root/.env" ]; then sed -n "s/^$1=//p" "$_slot_root/.env" | tail -1; fi; }
_slot_dev_db="${POSTGRES_DB:-$(_slot_env POSTGRES_DB)}"
_slot_dev_redis="$(_slot_env REDIS_URL)"
_slot_redis_db() { if [[ "$1" =~ ^rediss?://[^/]+/([0-9]+) ]]; then echo "${BASH_REMATCH[1]}"; else echo 0; fi; }

TEST_ENV_SLOT="${TEST_ENV_SLOT:-0}"
[[ "$TEST_ENV_SLOT" =~ ^[0-5]$ ]] || _slot_refuse "TEST_ENV_SLOT must be 0..5 (got '$TEST_ENV_SLOT')"
_n="$TEST_ENV_SLOT"
if [ "$_n" = 0 ]; then
  TEST_DB_NAME="${TEST_DB_NAME:-dgt_saas_test}"; TEST_LOCAL_DIR="$_slot_root/.local"; TEST_OUTPUT_SUFFIX=""
else
  TEST_DB_NAME="${TEST_DB_NAME:-dgt_saas_test_$_n}"; TEST_LOCAL_DIR="$_slot_root/.local/test-slot-$_n"; TEST_OUTPUT_SUFFIX="-slot-$_n"
fi
TEST_BACKEND_PORT="${TEST_BACKEND_PORT:-$((38110 + _n))}"
TEST_WEB_PORT="${TEST_WEB_PORT:-$((35273 + _n))}"
TEST_FAKE_AI_PORT="${TEST_FAKE_AI_PORT:-$((38190 + _n))}"
TEST_FAKE_TS_PORT="${TEST_FAKE_TS_PORT:-$((38170 + _n))}"
TEST_FAKE_WECOM_PORT="${TEST_FAKE_WECOM_PORT:-$((38160 + _n))}"
TEST_REDIS_URL="${TEST_REDIS_URL:-redis://localhost:6379/$((14 - _n))}"

if [ "$TEST_DB_NAME" = dgt_saas ] || [ "$TEST_DB_NAME" = "$_slot_dev_db" ]; then
  _slot_refuse "refusing the dev database $TEST_DB_NAME"
fi
for _p in "$TEST_BACKEND_PORT" "$TEST_WEB_PORT" "$TEST_FAKE_AI_PORT" "$TEST_FAKE_TS_PORT" "$TEST_FAKE_WECOM_PORT"; do
  case "$_p" in 38010 | 35173) _slot_refuse "refusing port $_p (dev backend 38010 / dev frontend 35173)" ;; esac
done
[ "$TEST_BACKEND_PORT" != "$TEST_WEB_PORT" ] || _slot_refuse "the backend and Vite ports are both $TEST_WEB_PORT"
[ "$TEST_FAKE_AI_PORT" != "$TEST_BACKEND_PORT" ] && [ "$TEST_FAKE_AI_PORT" != "$TEST_WEB_PORT" ] ||
  _slot_refuse "the fake AI port $TEST_FAKE_AI_PORT is also the backend or Vite port"
[ "$TEST_FAKE_TS_PORT" != "$TEST_BACKEND_PORT" ] && [ "$TEST_FAKE_TS_PORT" != "$TEST_WEB_PORT" ] && [ "$TEST_FAKE_TS_PORT" != "$TEST_FAKE_AI_PORT" ] ||
  _slot_refuse "the fake TypeSafe port $TEST_FAKE_TS_PORT is also the backend, Vite or fake AI port"
[ "$TEST_FAKE_WECOM_PORT" != "$TEST_BACKEND_PORT" ] && [ "$TEST_FAKE_WECOM_PORT" != "$TEST_WEB_PORT" ] &&
  [ "$TEST_FAKE_WECOM_PORT" != "$TEST_FAKE_AI_PORT" ] && [ "$TEST_FAKE_WECOM_PORT" != "$TEST_FAKE_TS_PORT" ] ||
  _slot_refuse "the fake WeCom port $TEST_FAKE_WECOM_PORT is also the backend, Vite, fake AI or fake TypeSafe port"
_r="$(_slot_redis_db "$TEST_REDIS_URL")"
[ "$_r" != 0 ] || _slot_refuse "refusing Redis DB 0 ($TEST_REDIS_URL): the dev backend uses it"
[ -z "$_slot_dev_redis" ] || [ "$_r" != "$(_slot_redis_db "$_slot_dev_redis")" ] ||
  _slot_refuse "refusing Redis DB $_r ($TEST_REDIS_URL): the dev backend uses it (.env REDIS_URL)"

# A TEST_DATABASE_URL in the environment (make test-api and test-backend.sh take it as given) must name this slot's own
# test database: one that points at the dev database, or at the database of another slot, would be wiped by the tests.
if [ -n "${TEST_DATABASE_URL:-}" ]; then
  _u="${TEST_DATABASE_URL#*://}"; _u="${_u#*/}"; _u="${_u%%\?*}"
  [ "$_u" = "$TEST_DB_NAME" ] ||
    _slot_refuse "TEST_DATABASE_URL names the database '$_u', but slot $TEST_ENV_SLOT's test database is '$TEST_DB_NAME'"
fi

export TEST_ENV_SLOT TEST_DB_NAME TEST_BACKEND_PORT TEST_WEB_PORT TEST_FAKE_AI_PORT TEST_FAKE_TS_PORT TEST_FAKE_WECOM_PORT TEST_REDIS_URL TEST_LOCAL_DIR TEST_OUTPUT_SUFFIX
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  for _k in TEST_ENV_SLOT TEST_DB_NAME TEST_BACKEND_PORT TEST_WEB_PORT TEST_FAKE_AI_PORT TEST_FAKE_TS_PORT TEST_FAKE_WECOM_PORT TEST_REDIS_URL TEST_LOCAL_DIR TEST_OUTPUT_SUFFIX; do
    echo "$_k=${!_k}"
  done
fi
