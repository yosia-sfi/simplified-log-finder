#!/bin/sh
# Creates the limited login role used by the finder at run time. Runs once, on first database start.
# Privileges are granted by backend migration 0002. The owner role (POSTGRES_USER) runs migrations.
set -e
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
    CREATE ROLE finder_app LOGIN PASSWORD '${APP_DB_PASSWORD}';
EOSQL
