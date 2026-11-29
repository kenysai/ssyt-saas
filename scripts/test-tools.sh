#!/usr/bin/env bash
# Run the Go tests that need the real resume converters (pdftotext, pdftoppm, antiword) inside an Alpine image
# built like the backend image (backend/Dockerfile.test-tools). On a developer machine without those tools the
# same tests skip; here they must run, so RESUMETEXT_REQUIRE_TOOLS=1 turns a missing tool into a failure.
#
# Usage: scripts/test-tools.sh [go test package patterns...]   (default: ./internal/pkg/resumetext/...)
# Needs Docker; touches no database, no port and no dev service. The Go build cache lives in a named volume.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE=dgt-saas-test-tools
docker build -q -t "$IMAGE" - < "$ROOT/backend/Dockerfile.test-tools" >/dev/null
[ "$#" -gt 0 ] || set -- ./internal/pkg/resumetext/...
# Copy through the Docker API: Jenkins and CI runners do not share the daemon's host paths.
container=$(docker create -v dgt-saas-test-tools-gocache:/gocache \
  -w /src -e RESUMETEXT_REQUIRE_TOOLS=1 "$IMAGE" go test -count=1 "$@")
trap 'docker rm -f "$container" >/dev/null 2>&1 || true' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
docker cp "$ROOT/backend/." "$container:/src"
docker start -a "$container"
# docker start --attach is not sufficient to propagate the container command's exit code.
status=$(docker inspect --format '{{.State.ExitCode}}' "$container")
exit "$status"
