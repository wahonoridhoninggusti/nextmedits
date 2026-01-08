#!/usr/bin/env bash
set -euo pipefail

# Usage: prune_partitions.sh <retention-days>
# Example: prune_partitions.sh 90
# Requires: PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE in env (psql will use them)

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <retention-days>"
  exit 2
fi

RETENTION=$1

psql -v ON_ERROR_STOP=1 -c "SELECT prune_hitlog_partitions(${RETENTION});"
