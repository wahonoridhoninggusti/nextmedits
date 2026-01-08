# User Activity Tracking (Go + Fiber)

Lightweight backend for tracking user activities and API hit logs. This document summarizes project features, architecture, configuration, and how to run the service locally or with Docker.

**Features**
- **Client registration:** register clients and generate `api_key` for logging (`POST /api/register`).
- **API hit logging:** ingest client hits via `POST /api/log` (written to Redis and flushed to Postgres).
- **User activity tracking:** append per-user activity events to Redis lists; recent reads prefer cache with DB fallback (`GET /api/activities/:user_id`).
- **Background worker:** worker flushes Redis activity/log queues into Postgres in batches for throughput and durability.
- **Authentication:** JWT-based token issuance via `POST /api/login` and middleware enforcement for protected endpoints.
- **Rate limiting:** per-client hourly quota enforced via Redis Lua script; configurable with `RATE_LIMIT_PER_HOUR`.
- **Partitioning support:** helper SQL and scripts under `sql/` to partition `hit_logs` for retention and performance.

**Quick start**
- With Docker (recommended):

```bash
docker-compose up --build
# service: http://localhost:8080
```

- Locally (requires Postgres + Redis running and env vars set):

```bash
# load env (see .env.example)
set -a
source .env
set +a

go run cmd/server/main.go
```

**Configuration (env)**
- `PORT` — server listen address (default `:8080`)
- `PG_DSN` — Postgres DSN (e.g. `postgres://postgres:password@db:5432/postgres?sslmode=disable`)
- `REDIS_ADDR` — Redis host:port (default `localhost:6379`)
- `REDIS_PASS` — Redis password (if any)
- `JWT_SECRET` — secret for signing JWT tokens
- `RATE_LIMIT_PER_HOUR` — integer per-client hourly quota (default: `1000`)

See `internal/config/config.go` for defaults and parsing behavior.

**HTTP API (summary)**
- `POST /api/register` — register client. Body: `{ "name": "Acme", "email": "ops@acme.test" }`. Returns `client_id` and `api_key`.
- `POST /api/login` — exchange `api_key` for a JWT. Body: `{ "api_key": "..." }`.
- `POST /api/log` — record an API hit. Body: `{ "api_key": "...", "endpoint": "/v1/x" }`. Accepted and buffered to Redis.
- `POST /api/activity` — (protected) append a user activity. Body: `{ "user_id":"u1", "type":"click", "metadata":"..." }`.
- `GET /api/activities/:user_id` — (protected) get recent activities; tries Redis cache then Postgres.
- `GET /api/usage/daily` — usage per client for last 7 days.
- `GET /api/usage/top` — top clients in last 24 hours.

Implementation details: routes and middleware are wired in `internal/server/server.go`.

**Architecture & data flow**
- Requests that append data (hits / activities) are written to Redis first for low latency (`internal/cache`).
- A background `Worker` (`internal/worker/worker.go`) periodically drains Redis (per-user and per-client lists) and performs batch inserts into Postgres via `internal/repo`.
- Recent reads are served from Redis when present; otherwise the service queries Postgres.

**Database schema**
- Created (if missing) by the repo layer on startup (`EnsureSchema`) and includes:
	- `users` — registered clients and API keys
	- `user_activities` — activity timeline
	- `hit_logs` — API hit logs (indexes on `api_key` and `client_id`)

See `internal/repo/repo.go` for exact DDL and queries.

**Redis usage**
- Per-user list keys: `activities:user:<user_id>` (LPUSH for writes, LPOP for flush)
- Active sets: `active_users`, `active_clients` to enumerate work targets for the worker
- Per-client logs: `logs:client:<api_key>`
- Cached usage/top: keys like `usage:top` and `usage:daily:<client_id>`

**Worker behavior**
- Periodic ticker (every 2s) calls `flushOnce` which:
	- enumerates active users, pops batches from `activities:user:*`, and inserts to `user_activities`.
	- enumerates active clients, pops log batches and inserts to `hit_logs`, invalidating usage caches when appropriate.
	- performs a background prefetch of `TopClients24h` every 5 minutes and caches results.

**Partitioning & maintenance**
- The repo includes SQL under `sql/ddl` and helper scripts in `sql/scripts` to create/destroy `hit_logs` partitions; useful for retention policies on large datasets.

**Security & operational notes**
- `api_key` is used to identify clients—treat it as a secret. For production: rotate keys, use HTTPS, and consider stronger auth flows.
- Tune Redis TTLs and worker batch sizes for throughput and memory usage.
- Monitor sizes of `active_*` sets and backlog in Redis to avoid data loss.

**Files to inspect**
- `cmd/server/main.go` — app entry point and lifecycle (server + worker)
- `internal/server/server.go` — route wiring and middleware
- `internal/handlers/*` — request handlers and input validation
- `internal/cache` — Redis helpers
- `internal/repo` — Postgres queries and schema
- `internal/worker` — flush logic and periodic tasks

**Quick troubleshooting**
- If Postgres connection fails, verify `PG_DSN` and network connectivity.
- If Redis errors occur, check `REDIS_ADDR` / `REDIS_PASS` and ensure Redis is reachable.
- Use `/health` to confirm HTTP server is up.

**Local .env example**
See `.env.example` added to repository — copy to `.env` and adjust values for local runs.

**Want changes?**
- I can: add example requests with full sample JSON, add OpenAPI snippets from `openapi.yaml`, or create a small `Makefile` for common tasks. Tell me which you'd like.

