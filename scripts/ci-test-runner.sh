#!/usr/bin/env bash
set -euo pipefail
cd /workspace
. ./scripts/ci-retry.sh
cleanup() { ./scripts/test-backend.sh down || true; }
trap cleanup EXIT
# Installation and browser dependencies are already in the lockfile-based image
# layer. Query advisories live on every build, even when dependencies are cached.
ci_retry npm --prefix frontend audit --audit-level=moderate
make test-all
# test-e2e.sh already checks TypeScript and builds the production app before E2E.
