#!/usr/bin/env bash
set -euo pipefail

# Usage: create_partition.sh [YYYY-MM-DD]
# Requires: PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE in env (psql will use them)

DATE=${1:-$(date -u +%Y-%m-%d)}

psql -v ON_ERROR_STOP=1 -c "SELECT create_hitlog_partition('${DATE}'::date);"
