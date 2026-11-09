#!/usr/bin/env bash
set -euo pipefail
cd /workspace
cleanup() { ./scripts/test-backend.sh down || true; }
trap cleanup EXIT
npm --prefix frontend ci
npm --prefix frontend audit --audit-level=moderate
(cd frontend && npx playwright install --with-deps chromium)
make test-all
npm --prefix frontend run build
