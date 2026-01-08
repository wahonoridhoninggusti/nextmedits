-- DDL: Create tables and partitioning for hit_logs
-- Usage: psql -f hit_logs_partitioning.sql

-- users table (clients)
CREATE TABLE IF NOT EXISTS users (
  id BIGSERIAL PRIMARY KEY,
  client_id TEXT NOT NULL UNIQUE,
  name TEXT,
  email TEXT UNIQUE,
  api_key TEXT NOT NULL UNIQUE,
  created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT now()
);

-- Parent partitioned table for hit logs (partitioned by created_at daily)
CREATE TABLE IF NOT EXISTS hit_logs (
  id BIGSERIAL PRIMARY KEY,
  client_id TEXT NOT NULL,
  api_key TEXT NOT NULL,
  endpoint TEXT NOT NULL,
  ip TEXT,
  created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT now()
) PARTITION BY RANGE (created_at);

-- Note: indexes are created per-partition by the partition creation function below.

-- Function to create a daily partition for a given date.
CREATE OR REPLACE FUNCTION create_hitlog_partition(p_date date)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  start_ts timestamptz := date_trunc('day', p_date)::timestamptz;
  end_ts timestamptz := start_ts + interval '1 day';
  part_name text := format('hit_logs_%s', to_char(start_ts, 'YYYY_MM_DD'));
  create_sql text;
BEGIN
  -- create partition if not exists
  create_sql := format('CREATE TABLE IF NOT EXISTS %I PARTITION OF hit_logs FOR VALUES FROM (%L) TO (%L);', part_name, start_ts, end_ts);
  EXECUTE create_sql;

  -- create indexes on the new partition (if not exists)
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (api_key);', 'idx_'||part_name||'_api_key', part_name);
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (client_id);', 'idx_'||part_name||'_client_id', part_name);
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (created_at DESC);', 'idx_'||part_name||'_created_at', part_name);
END;
$$;

-- Function to prune (drop) partitions older than given retention days.
-- It expects partitions named hit_logs_YYYY_MM_DD (created by create_hitlog_partition)
CREATE OR REPLACE FUNCTION prune_hitlog_partitions(retention_days int)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  r record;
  part_date date;
  cutoff date := (now() at time zone 'utc')::date - retention_days;
  part_name text;
BEGIN
  FOR r IN SELECT inhrelid::regclass::text AS child FROM pg_inherits WHERE inhparent = 'hit_logs'::regclass LOOP
    part_name := r.child;
    -- try to extract YYYY_MM_DD suffix
    BEGIN
      part_date := to_date(regexp_replace(part_name, '^.*?(\d{4}_\d{2}_\d{2})$', '\1'), 'YYYY_MM_DD');
    EXCEPTION WHEN others THEN
      part_date := NULL;
    END;
    IF part_date IS NOT NULL AND part_date < cutoff THEN
      EXECUTE format('DROP TABLE IF EXISTS %I;', part_name);
    END IF;
  END LOOP;
END;
$$;

-- Convenience: create today's partition
SELECT create_hitlog_partition(now()::date);
