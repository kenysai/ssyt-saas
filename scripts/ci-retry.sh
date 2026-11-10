#!/usr/bin/env bash
# Bounded retries for external services; every attempt must still pass its checks.
ci_retry() {
  local attempt status
  for attempt in 1 2 3; do
    if "$@"; then return 0; else status=$?; fi
    if [ "$attempt" = 3 ]; then return "$status"; fi
    echo "External command failed (exit $status); retry $attempt/2" >&2
    sleep "${CI_RETRY_DELAY:-5}"
  done
}
