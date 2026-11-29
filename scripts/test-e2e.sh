#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../frontend"
if [ "${CI:-}" = true ]; then
  # Compile once before Chromium starts, instead of serving/translating thousands
  # of development modules on the shared, memory-constrained Jenkins machine.
  npm run build
  npx playwright test e2e/dev-server-security.spec.ts
  E2E_PREVIEW=1 npx playwright test "$@"
else
  npx playwright test "$@"
fi
