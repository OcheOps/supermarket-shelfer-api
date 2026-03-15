# Supermarket Shelfer OS

An **offline-first retail SaaS platform** for supermarkets and similar B2B retail businesses. The system consists of a Go cloud backend, a Next.js management dashboard, and is designed to support offline branch desktop POS apps that sync data to the cloud.

---

## Product Overview

Supermarket Shelfer OS has four main components:

1. **Cloud Backend** (this repo - `supermarket-shelfer-api/`) - Go REST API, PostgreSQL, multi-tenant from day one
2. **Web Dashboard** (`shelfer-dashboard/`) - Next.js management dashboard for owners and managers
3. **Branch Desktop POS App** - built separately, stores data locally in SQLite, syncs events to the cloud
4. **Messaging/Reporting Layer** - WhatsApp summaries and alerts (future)

### What the platform supports

- Multi-tenant supermarket businesses
- Single Branch and Multi Branch subscription tiers
- Branch/device registration and health monitoring
- Cashier / manager / owner roles with RBAC
- Sync ingestion from offline desktop POS clients
- Product and inventory management with concurrency-safe stock mutations
- Sales ingestion and reporting
- Subscription enforcement (branch limits, user limits, feature flags)
- Audit logging of all mutations
- Real-time SSE event streaming to the dashboard
- Structured machine-readable API error codes

---

## Architecture

- **Modular monolith** - single deployable Go binary, clean package boundaries
- **Multi-tenant** - row-level tenant isolation enforced in every query
- **Repository pattern** - all DB access through typed repositories using pgx
- **Transactional integrity** - sync events, tenant creation, and inventory mutations wrapped in database transactions
- **JWT auth** - access + refresh tokens with rotation and revocation
- **DBTX interface** - repositories accept both `*pgxpool.Pool` and `pgx.Tx`, enabling transactional composition
- **Embedded migrations** - SQL files compiled into the binary, auto-run on startup when configured
- **SSE broker** - tenant-scoped pub/sub for real-time dashboard updates after sync events

---

## Tech Stack

### Backend
- Go
- PostgreSQL 16
- Chi (HTTP router)
- pgx v5 (database driver)
- golang-jwt (JWT)
- bcrypt (password hashing)
- slog (structured logging)
- testcontainers-go (integration tests)

### Dashboard
- Next.js 16 (App Router)
- TypeScript
- Tailwind CSS
- shadcn/ui
- TanStack Query
- React Hook Form + Zod
- Axios
- Zustand (auth state)
- Recharts

---

## Quick Start

### Prerequisites

- Go 1.25+
- Node.js 18+
- Docker & Docker Compose

### 1. Start the database

```bash
cd supermarket-shelfer-api
cp .env.example .env
docker compose up -d db
```

### 2. Start the backend with auto-migrations

```bash
# Source env vars and start with embedded migration runner
set -a && source .env && set +a
RUN_MIGRATIONS_ON_START=true go run ./cmd/api
```

The API will be available at `http://localhost:8080`.

### 3. Seed demo data

In a separate terminal:

```bash
cd supermarket-shelfer-api
set -a && source .env && set +a
go run ./cmd/seed
```

This creates two demo tenants with realistic data:

| Tenant | Plan | Email | Password |
|--------|------|-------|----------|
| Pick and Pay Demo Single | Single Branch | `owner@single-demo.com` | `demo1234` |
| Pick and Pay Demo Multi | Multi Branch | `owner@multi-demo.com` | `demo1234` |

Each tenant comes with branches, devices, users (owner + managers + cashiers), 25 products, per-branch inventory, and 14-30 days of sales history.

### 4. Start the dashboard

```bash
cd shelfer-dashboard
npm install
npm run dev
```

The dashboard will be available at `http://localhost:3000`.

Open `http://localhost:3000/login` and sign in with either demo account.

---

## API Endpoints

### Public

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Health check (pings database) |
| POST | `/api/v1/auth/login` | Login with email/password |
| POST | `/api/v1/auth/refresh` | Refresh access token (rotates refresh token) |
| POST | `/api/v1/tenants` | Register a new tenant |

### Protected (require JWT Bearer token)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/tenants/{id}` | Get tenant |
| POST | `/api/v1/users` | Create user |
| GET | `/api/v1/users` | List users |
| GET | `/api/v1/users/{id}` | Get user by ID |
| PUT | `/api/v1/users/{id}/role` | Update user role |
| PUT | `/api/v1/users/{id}/password` | Change user password |
| PATCH | `/api/v1/users/{id}/deactivate` | Deactivate user |
| POST | `/api/v1/branches` | Create branch |
| GET | `/api/v1/branches` | List branches |
| GET | `/api/v1/branches/{id}` | Get branch by ID |
| PATCH | `/api/v1/branches/{id}/deactivate` | Deactivate branch |
| POST | `/api/v1/products` | Create product |
| PUT | `/api/v1/products/{id}` | Update product |
| GET | `/api/v1/products` | List products |
| GET | `/api/v1/products/{id}` | Get product by ID |
| PATCH | `/api/v1/products/{id}/deactivate` | Deactivate product |
| POST | `/api/v1/devices/register` | Register device |
| POST | `/api/v1/devices/heartbeat` | Device heartbeat |
| GET | `/api/v1/devices` | List devices by branch |
| PATCH | `/api/v1/devices/{id}/deactivate` | Deactivate device |
| GET | `/api/v1/inventory` | List branch inventory |
| POST | `/api/v1/inventory/adjust` | Adjust stock |
| POST | `/api/v1/sync/events` | Ingest sync events from POS |
| GET | `/api/v1/sales` | List sales |
| GET | `/api/v1/reports/daily-summary` | Daily sales summary |
| GET | `/api/v1/subscription` | Get subscription |
| PUT | `/api/v1/subscription` | Update subscription |
| GET | `/api/v1/events/stream` | SSE stream for real-time updates |

---

## API Response Format

### Success

```json
{
  "data": { ... },
  "request_id": "abc-123"
}
```

### Paginated lists

```json
{
  "data": [ ... ],
  "pagination": {
    "page": 1,
    "per_page": 50,
    "total_count": 142,
    "total_pages": 3
  },
  "request_id": "abc-123"
}
```

### Errors

```json
{
  "error": {
    "code": "subscription_branch_limit_reached",
    "message": "subscription limit reached"
  },
  "request_id": "abc-123"
}
```

### Error Codes

| Code | HTTP Status | Meaning |
|------|-------------|---------|
| `bad_request` | 400 | Invalid request payload |
| `validation_failed` | 422 | Field-level validation errors |
| `unauthorized` | 401 | Invalid or expired credentials |
| `forbidden` | 403 | Insufficient role permissions |
| `not_found` | 404 | Resource does not exist |
| `conflict` | 409 | Duplicate resource |
| `subscription_branch_limit_reached` | 402 | Branch limit for current plan |
| `subscription_user_limit_reached` | 402 | User limit for current plan |
| `subscription_inactive` | 402 | Subscription expired or canceled |
| `duplicate_event` | - | Sync event already processed |
| `rate_limited` | 429 | Too many requests |
| `internal_error` | 500 | Unexpected server error |
| `service_unavailable` | 503 | Database unreachable |

---

## Sync Ingestion

The sync endpoint (`POST /api/v1/sync/events`) accepts batches of events from offline POS clients. Each event is processed in its own database transaction.

Supported event types:

| Event Type | What it does |
|------------|-------------|
| `sale.created` | Creates sale + line items, decrements inventory, records movements - all atomic |
| `inventory.adjusted` | Adjusts stock quantity, records movement |
| `device.heartbeat` | Updates device last_seen_at |

Idempotency: events are deduplicated by `event_id`. Resubmitting a processed event returns `"status": "skipped"`. Failed events can be retried.

After each successful event, the SSE broker publishes to connected dashboard clients for real-time updates.

---

## Subscription Tiers

| Feature | Single | Multi Branch |
|---------|--------|-------------|
| Max branches | 1 | 10 |
| Max users | 5 | 50 |
| WhatsApp summary | Yes | Yes |
| Branch comparison | No | Yes |
| Advanced reports | No | Yes |
| Cross-branch search | No | Yes |

Enforcement is applied at the service layer. Attempting to exceed limits returns structured error codes.

---

## Roles & Permissions

| Role | Dashboard Access | Can Manage |
|------|-----------------|------------|
| `super_admin` | Full | Everything |
| `owner` | Full tenant dashboard | Users, branches, products, devices, subscription |
| `branch_manager` | Operational views | Users (limited), products, devices |
| `cashier` | Not intended for dashboard | POS only |

Role checks are enforced in middleware. The dashboard sidebar hides items the user's role cannot access.

---

## Backend Project Structure

```
supermarket-shelfer-api/
  cmd/
    api/                      - API server entrypoint with embedded migrations
    seed/                     - Demo data seed tool
  internal/
    config/                   - Environment-based configuration
    domain/                   - Domain models (tenant, user, branch, product, sale, etc.)
    types/                    - Shared types (errors, error codes, pagination)
    auth/                     - JWT generation/validation, bcrypt, token hashing
    repository/               - Database access layer (all use DBTX interface)
    service/                  - Business logic (transactional sync, audit, subscription enforcement)
    http/
      handlers/               - HTTP request handlers
      middleware/              - Auth, CORS, rate limiting, request ID, logging, recovery
      response/               - Structured JSON response helpers
      router.go               - Route definitions
    platform/
      db/                     - Connection pool, TxManager, embedded migration runner
      logger/                 - Structured JSON logging (slog)
      id/                     - UUID generation
      timeutil/               - Time utilities
    sse/                      - Server-Sent Events broker for real-time updates
    testutil/                 - Test helpers (testcontainers, seed, assertions)
  migrations/                 - SQL migration files (embedded into binary)
  docs/
    openapi.yaml              - OpenAPI 3.0 specification
```

## Dashboard Project Structure

```
shelfer-dashboard/
  src/
    app/
      (auth)/login/           - Login page
      (dashboard)/            - Protected dashboard layout
        overview/             - Dashboard overview with stats + chart
        products/             - Full CRUD: table, create, edit, deactivate
        inventory/            - Branch-filtered inventory with stock adjustment
        sales/                - Paginated sales history
        branches/             - Branch management with create/deactivate
        users/                - User management with role selector
        devices/              - Device health monitoring with status badges
        subscription/         - Plan details, features, upgrade CTA
    components/
      ui/                     - shadcn/ui components
      layout/                 - Sidebar, topbar, auth guard, providers
      dashboard/              - Stat cards
      tables/                 - Reusable DataTable with pagination/skeletons/empty states
      forms/                  - Zod-validated forms (product form)
    lib/
      api/                    - Axios client with JWT injection + refresh queue
      auth/                   - Zustand auth store with JWT parsing
      hooks/                  - TanStack Query hooks
    types/                    - API envelope types, domain models, error code map
```

---

## Configuration

All backend configuration is via environment variables. See `.env.example`:

| Variable | Default | Description |
|----------|---------|-------------|
| `APP_ENV` | `development` | Environment name |
| `APP_PORT` | `8080` | Server port |
| `APP_LOG_LEVEL` | `info` | Log level (debug/info/warn/error) |
| `RUN_MIGRATIONS_ON_START` | `false` | Auto-run embedded migrations |
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `shelfer` | Database user |
| `DB_PASSWORD` | `shelfer_secret` | Database password |
| `DB_NAME` | `shelfer_db` | Database name |
| `JWT_SECRET` | (required) | JWT signing secret |
| `JWT_ACCESS_TOKEN_TTL` | `15m` | Access token lifetime |
| `JWT_REFRESH_TOKEN_TTL` | `168h` | Refresh token lifetime (7 days) |
| `CORS_ALLOWED_ORIGINS` | `localhost:3000,localhost:5173` | Comma-separated origins |
| `CORS_ALLOW_CREDENTIALS` | `true` | Allow credentials in CORS |

Dashboard configuration (`.env.local`):

| Variable | Default | Description |
|----------|---------|-------------|
| `NEXT_PUBLIC_API_BASE_URL` | `http://localhost:8080` | Backend API URL |

---

## Testing

### Backend unit tests

```bash
cd supermarket-shelfer-api
make test
```

24 unit tests covering: JWT, bcrypt, token hashing, subscription logic, role validation, error types, response formatting, pagination.

### Backend integration tests (requires Docker)

```bash
make test-integration
```

18 integration tests against real PostgreSQL via testcontainers:

- Sale created happy path (full transactional flow)
- Sale created rollback on failure (FK violation)
- Sync idempotency (duplicate event skipped)
- Failed event retry
- Inventory adjustment (service-level with audit)
- Concurrent inventory mutations (20 goroutines, no lost updates)
- Mixed concurrent adds/deducts (net-zero verification)
- Tenant creation transactional (happy path + rollback on duplicate email)
- Refresh token rotation (login -> refresh -> old revoked -> new valid)

### Dashboard build verification

```bash
cd shelfer-dashboard
npm run build
```

---

## Development Commands

### Backend (Makefile)

```bash
make dev                # Run API server
make build              # Build binary
make test               # Run unit tests
make test-integration   # Run integration tests (needs Docker)
make seed               # Seed demo data
make docker-up          # Start PostgreSQL
make docker-down        # Stop PostgreSQL
make migrate-up         # Run migrations (needs golang-migrate CLI)
make migrate-down       # Rollback last migration
make setup              # Full local setup: DB + migrations + seed
```

### Dashboard

```bash
cd shelfer-dashboard
npm run dev             # Start dev server on :3000
npm run build           # Production build
npm run lint            # Lint
```

---

## Database Schema

14 tables with proper foreign keys, unique indexes, and constraints:

- `tenants` - multi-tenant root
- `subscriptions` - tier, status, limits, feature flags (1:1 with tenant)
- `users` - email unique globally, role enum, soft-delete via is_active
- `branches` - per-tenant, unique code per tenant
- `devices` - per-branch, heartbeat tracking
- `products` - per-tenant catalog, unique SKU per tenant
- `branch_inventory` - per-branch stock levels, unique (branch, product)
- `inventory_movements` - full audit trail of stock changes
- `sales` - per-branch transactions from POS sync
- `sale_items` - line items per sale
- `sync_events` - idempotent event log with status tracking
- `audit_logs` - who did what and when
- `refresh_tokens` - hashed tokens with revocation chain
- `schema_migrations` - embedded migration tracking

---

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| Modular monolith, not microservices | Simpler to deploy and reason about for an MVP. Clean package boundaries allow future extraction |
| pgx + handwritten SQL, not ORM | Full control over queries, explicit tenant scoping, transaction composition via DBTX interface |
| Embedded migrations | Binary is self-contained. No need for golang-migrate CLI in production |
| Per-event transactions in sync | Each sync event succeeds or fails independently. Partial batch failures don't corrupt data |
| Upsert with ON CONFLICT for inventory | PostgreSQL row-level locking ensures concurrent stock mutations are serialized |
| Refresh token hashing (SHA-256) | Tokens stored as hashes. Compromise of the DB doesn't expose raw tokens |
| SSE over WebSocket | Simpler protocol, sufficient for dashboard notifications, works through HTTP proxies |
| Zustand for auth state | Lightweight, persisted to localStorage, works with Next.js client components |
| shadcn/ui | Copy-paste component library, no runtime dependency, full control over styling |

---

## OpenAPI Specification

The full API spec is available at `docs/openapi.yaml`. It covers all endpoints, request/response schemas, error codes, pagination, and authentication.

You can view it with any OpenAPI viewer like [Swagger Editor](https://editor.swagger.io/) or VS Code's OpenAPI extension.
