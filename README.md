# Gatekeeper

## Table of Contents

- [TL;DR](#tldr)
- [Problem](#problem)
- [Solution](#solution)
- [How It Works](#how-it-works)
  - [Request flow](#request-flow)
  - [With the rest of the ecosystem](#with-the-rest-of-the-ecosystem)
  - [Without other systems](#without-other-systems)
- [Where This Breaks](#where-this-breaks)
- [Tech Stack](#tech-stack)
- [API](#api)
- [Running Locally](#running-locally)
- [Tests](#tests)
- [Scope](#scope)

## TL;DR

- Internal service that decides whether a product backend may **start an expensive operation now**.
- Every request gets one answer: **ALLOW** (here is a permit), **WAIT** (bounded) or **REJECT** (with a reason).
- Limits are on **how many run at the same time**, not how many arrive per second.
- Limits apply at three levels per resource: **global → product → tenant**. All must have room.
- Policies live in **PostgreSQL**; active permits live in **Redis** so many Gatekeeper instances share one count.
- Permits are leases: release them when done, or they expire.

## Problem

- Shared resources are finite: DB connections, workers, external API quotas.
- One tenant or one heavy workload can use all of it, so everyone else slows down or fails.
- Rate limiting doesn't fix this: 10 requests/sec of a 60-second job still piles up 600 running jobs.
- Limits enforced inside each app instance don't add up: 5 instances × "max 10" = 50 actually running.

## Solution

- **One place counts running work** for every product, tenant and resource, across all instances.
- **Acquire before work, release after.** Callers ask for a permit and hold it while the work runs.
- **Hierarchical limits per resource** (a resource is a named operation like `pdf-parsing`):
  - Global: total running for that resource.
  - Product: one product can't take all global capacity.
  - Tenant: one tenant can't take all of its product's capacity.
- **Atomic check-and-reserve**: one Redis Lua script checks every level and reserves in one step, so concurrent requests can't overshoot.
- **Idempotent**: retrying an acquire with the same idempotency key returns the original permit instead of taking a second slot; repeated releases free the slot only once.
- **Bounded waiting**: optional, capped by policy (max wait time, max waiters). Cancels when the caller leaves.
- **Leases**: each permit has a TTL so a crashed caller can't hold capacity forever.

## How It Works

### Request flow

```
Product backend                     Gatekeeper                         Stores
───────────────                     ──────────                         ──────
1. user request arrives
2. resolve tenant + resource
3. POST /permits/acquire  ───────►  load policy for resource  ───────► PostgreSQL
                                    atomic check + reserve    ───────► Redis
                          ◄───────  ALLOW (permit id, expiry)
                                    or 429 REJECT / wait timeout
4. do the protected work
5. POST /permits/{id}/release ───►  free slot (once)          ───────► Redis
   (in defer / finally)
```

- The policy is found by resource name (`policy.name == resource`).
- Rejections carry a stable reason code (e.g. `CAPACITY_EXCEEDED`, `WAIT_TIMEOUT`) so callers can decide whether to retry.

### With the rest of the ecosystem

| System                      | Role                                                       | Why it's needed                                               |
| --------------------------- | ---------------------------------------------------------- | ------------------------------------------------------------- |
| Product backends            | Call acquire/release around protected work                 | They own the work and the tenant data; Gatekeeper only counts |
| PostgreSQL                  | Stores policies                                            | Limits must survive restarts and be editable without a deploy |
| Redis                       | Stores active permits, counters, idempotency keys, waiters | Shared, atomic state for every Gatekeeper instance            |
| Load balancer               | Spreads calls across Gatekeeper instances                  | Any instance can serve any request, since state is in Redis   |

- Products keep their own tenant records. Gatekeeper never reads product databases.
- End users never call Gatekeeper; only trusted backends do.

### Without other systems

- **Without Redis (in-memory store)**: works for **one instance only**. Counts sit in process memory, so they're lost on restart and not shared. Fine for local dev and tests.
- **Without PostgreSQL**: no policies, so no resource can be admitted. Gatekeeper refuses to start.
- **Without Gatekeeper (product falls back)**: the product must choose to fail closed (stop the work) or fail open (run unprotected). Gatekeeper doesn't choose for it.
- **Redis goes down at runtime**: acquire errors out, so it **fails closed**: no permits are granted, rather than unlimited ones.

## Where This Breaks

- **Expired permit, work still running**: the slot is freed while the old work continues, so the real resource can be oversubscribed. Leases can't stop a process; fencing tokens would be needed for strict safety.
- **Caller forgets to release**: capacity is held until the lease expires. Short TTLs recover faster, but long jobs then need renewal.
- **Redis is a single point of failure**: if it's down, nothing is admitted (by design). Its availability is Gatekeeper's availability.
- **Redis loses data** (restart without persistence, failover lag): counters reset, and capacity can be briefly overshot.
- **Extra latency**: every protected operation adds a network round trip plus a Redis call. That's bad for cheap, high-volume work; use rate limiting there.
- **Waiting is polling**: waiters retry every 50 ms. Fine at small scale, wasteful with many waiters. There's no fairness guarantee (FIFO is not promised).
- **Hot resource**: all instances hit the same Redis keys for one resource, so Redis throughput caps that resource's admission rate.
- **Policy changes don't touch active permits**: lowering a limit takes effect only as existing permits finish.
- **Not a distributed lock**: a permit says "you may run", not "you are the only one". Repeating the work safely is still the product's job.

## Tech Stack

Go, Gin, GORM, PostgreSQL, Redis (Lua scripts), goose, Swagger, Testcontainers and Docker.

## API

| Endpoint                            | Purpose                                 |
| ----------------------------------- | --------------------------------------- |
| `POST /api/v1/permits/acquire`      | Acquire a permit (ALLOW / WAIT / REJECT) |
| `POST /api/v1/permits/{id}/release` | Release a permit (idempotent)           |
| `POST /api/v1/permits/{id}/renew`   | Extend a permit's lease                 |
| `GET /api/v1/permits/{id}`          | Get a permit                            |
| `GET /api/v1/permits`               | List permits (filters + cursor)         |
| `GET/POST/PUT/DELETE /api/v1/policies` | Manage policies                      |
| `GET /live`, `GET /ready`           | Liveness / readiness                    |

Swagger UI: `http://localhost:8080/docs/v1/index.html`

## Running Locally

```bash
cp .env.example .env
docker compose -f docker-compose.dev.yaml --env-file .env up -d

set -a; source .env; set +a
export DATABASE_URL="postgres://$DB_USER:$DB_PASSWORD@$DB_HOST:$DB_PORT/$DB_NAME?sslmode=$DB_SSLMODE"
goose -dir migrations postgres "$DATABASE_URL" up
goose -dir seeds -no-versioning postgres "$DATABASE_URL" up

go run ./cmd/api
```

Full stack in Docker: `cp .env.prod.example .env` (set the passwords), then `docker compose -f docker-compose.prod.yaml up --build`. Migrations are run separately with goose.

## Tests

```bash
go test ./internal/... -race                  # unit tests (in-memory store)
go test ./tests/integration/... -count=1      # real Postgres + Redis via Testcontainers (needs Docker)
```

## Scope

Done for now. Not included: authentication, tenant/product registration, policy history, Prometheus metrics, tracing and load tests.
