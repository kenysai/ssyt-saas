#!/usr/bin/env bash
set -euo pipefail
cd /workspace
. ./scripts/ci-retry.sh
cleanup() { ./scripts/test-backend.sh down || true; }
trap cleanup EXIT
ci_retry npm --prefix frontend ci
ci_retry npm --prefix frontend audit --audit-level=moderate
(cd frontend && ci_retry npx playwright install --with-deps chromium)
make test-all
npm --prefix frontend run build
