#!/bin/sh
set -eu

host=${PGHOST:-db}
port=${PGPORT:-5432}
timeout=${DB_WAIT_TIMEOUT:-60}

echo "Waiting for Postgres at ${host}:${port} (timeout ${timeout}s) ..."

i=0
while [ $i -lt "$timeout" ]; do
  if pg_isready -h "$host" -p "$port" >/dev/null 2>&1; then
    echo "Postgres is ready"
    exec "$@"
  fi
  i=$((i+1))
  sleep 1
done

echo "Timed out waiting for Postgres at ${host}:${port}" >&2
exit 1
