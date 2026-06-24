#!/bin/sh
set -e
echo "Running database migrations..."
/usr/local/bin/migrate -path /app/migrations -database "$DATABASE_URL" up
echo "Starting server..."
exec /app/server
