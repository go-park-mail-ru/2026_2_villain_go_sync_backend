#!/usr/bin/env bash
set -euo pipefail

POSTGRES_PASSWORD="$(openssl rand -hex 24)"
export POSTGRES_PASSWORD
container="$(docker run --rm -d --tmpfs /var/lib/postgresql/data \
    -e POSTGRES_PASSWORD -p 127.0.0.1::5432 \
    postgres:17-alpine -c shared_preload_libraries=pg_stat_statements)"
trap 'docker stop "$container" >/dev/null' EXIT

for attempt in {1..60}; do
    if docker exec "$container" pg_isready -q -h 127.0.0.1 -U postgres; then
        break
    fi
    sleep 1
done

cat db/migrations/*.up.sql db/runtime-roles.sql | docker exec -i "$container" sh -ec '
    export AUTH_DB_PASSWORD="$POSTGRES_PASSWORD" VACANCY_DB_PASSWORD="$POSTGRES_PASSWORD"
    export SEEKER_DB_PASSWORD="$POSTGRES_PASSWORD" APPLICATION_DB_PASSWORD="$POSTGRES_PASSWORD"
    export NOTIFICATION_DB_PASSWORD="$POSTGRES_PASSWORD"
    exec psql -X -q -U postgres -v ON_ERROR_STOP=1
'

address="$(docker port "$container" 5432/tcp)"
export NOTIFICATION_TEST_DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@$address/postgres?sslmode=disable"
go test -count=1 -run '^TestNotificationsPostgres$' ./cmd/gateway
