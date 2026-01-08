Postgres partitioning utilities for hit_logs

Files:
- `hit_logs_partitioning.sql` — DDL to create `users`, `hit_logs` parent table, `create_hitlog_partition` and `prune_hitlog_partitions` functions. Run once with `psql -f hit_logs_partitioning.sql`.
- `scripts/create_partition.sh` — small wrapper to call `create_hitlog_partition` for a date (defaults to today).
- `scripts/prune_partitions.sh` — wrapper to call `prune_hitlog_partitions` with retention in days.

Environment:
- Ensure `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE` are set for `psql` or use `~/.pgpass`.

Example usage:
```
# create today's partition
PGHOST=... PGUSER=... PGPASSWORD=... PGDATABASE=mydb ./scripts/create_partition.sh

# create partition for tomorrow
./scripts/create_partition.sh 2026-01-08

# prune partitions older than 90 days
./scripts/prune_partitions.sh 90
```

Cron suggestion (run daily at 00:05 UTC to create today's partition):
```
5 0 * * * /path/to/nextmedis/sql/scripts/create_partition.sh >> /var/log/create_partition.log 2>&1
```
