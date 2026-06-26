#!/bin/bash
# Import a data dump into the local dev postgres container
set -euo pipefail

INPUT="${1:-}"
if [ -z "$INPUT" ]; then
  echo "Usage: $0 <dump_file.sql>"
  exit 1
fi
if [ ! -f "$INPUT" ]; then
  echo "File not found: $INPUT"
  exit 1
fi

CONTAINER="dgt-postgres"

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="$SCRIPT_DIR/../.env"
if [ -f "$ENV_FILE" ]; then
  export $(grep -v '^#' "$ENV_FILE" | grep -E '^POSTGRES_(USER|PASSWORD|DB)=' | xargs)
fi

POSTGRES_USER="${POSTGRES_USER:-dgt}"
POSTGRES_DB="${POSTGRES_DB:-dgt_saas}"

echo "Importing $INPUT → $CONTAINER ($POSTGRES_DB) ..."
echo "WARNING: This will TRUNCATE all tables first. Ctrl-C to abort."
sleep 3

# Truncate all data tables (preserve schema_migrations)
docker exec -e PGPASSWORD="$POSTGRES_PASSWORD" "$CONTAINER" \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "
    DO \$\$ DECLARE
      r RECORD;
    BEGIN
      FOR r IN SELECT tablename FROM pg_tables
               WHERE schemaname = 'public' AND tablename != 'schema_migrations'
      LOOP
        EXECUTE 'TRUNCATE TABLE ' || quote_ident(r.tablename) || ' CASCADE';
      END LOOP;
    END \$\$;
  "

# Import dump
docker exec -i -e PGPASSWORD="$POSTGRES_PASSWORD" "$CONTAINER" \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" < "$INPUT"

echo "Done."
