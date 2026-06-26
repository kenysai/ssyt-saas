#!/bin/bash
# Export data-only dump from production postgres container
set -euo pipefail

OUTPUT="${1:-prod_data_$(date +%Y%m%d_%H%M%S).sql}"
CONTAINER="dgt-postgres"

# Load env from .env in repo root
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="$SCRIPT_DIR/../.env"
if [ -f "$ENV_FILE" ]; then
  export $(grep -v '^#' "$ENV_FILE" | grep -E '^POSTGRES_(USER|PASSWORD|DB)=' | xargs)
fi

POSTGRES_USER="${POSTGRES_USER:-dgt}"
POSTGRES_DB="${POSTGRES_DB:-dgt_saas}"

echo "Exporting data from $CONTAINER ($POSTGRES_DB) → $OUTPUT ..."

docker exec -e PGPASSWORD="$POSTGRES_PASSWORD" "$CONTAINER" \
  pg_dump \
    -U "$POSTGRES_USER" \
    -d "$POSTGRES_DB" \
    --data-only \
    --disable-triggers \
    --no-owner \
    --no-privileges \
    -T schema_migrations \
  > "$OUTPUT"

echo "Done: $OUTPUT ($(du -sh "$OUTPUT" | cut -f1))"
