#!/bin/sh
# A private, durable pre-migration backup. Never restore automatically over live writes.
set -eu
umask 077
backup_dir=${DEPLOY_BACKUP_DIR:-/var/backups/dgt-saas}
mkdir -p "$backup_dir"
backup_file="$backup_dir/predeploy-${BUILD_NUMBER:?BUILD_NUMBER required}.dump"
if ! docker inspect dgt-postgres >/dev/null 2>&1; then
    echo 'First deployment: no existing database to back up'
    exit 0
fi
docker exec dgt-postgres sh -c 'exec pg_dump -U "${POSTGRES_USER:-dgt}" -d "${POSTGRES_DB:-dgt_saas}" -Fc' > "$backup_file.partial"
test -s "$backup_file.partial"
docker exec -i dgt-postgres pg_restore --list < "$backup_file.partial" > /dev/null
mv "$backup_file.partial" "$backup_file"
echo 'Pre-deploy database backup verified'
