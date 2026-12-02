#!/usr/bin/env bash
set -euo pipefail
cd /workspace
. ./scripts/ci-retry.sh
cleanup() { ./scripts/test-backend.sh down || true; }
trap cleanup EXIT
# Installation and browser dependencies are already in the lockfile-based image
# layer, which installs with --no-audit. Query advisories live on every build,
# even when dependencies are cached, and only over the packages that ship: a
# vulnerable runtime dependency blocks the deployment, a dev-only tool does not.
ci_retry npm --prefix frontend audit --omit=dev --audit-level=high
make test-all
# test-e2e.sh already checks TypeScript and builds the production app before E2E.
