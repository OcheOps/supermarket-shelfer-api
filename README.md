# Supermarket Shelfer OS - Backend API

Cloud backend for the Supermarket Shelfer OS retail platform.

## Prerequisites

- Go 1.23+
- Docker & Docker Compose
- [golang-migrate CLI](https://github.com/golang-migrate/migrate/tree/master/cmd/migrate)

## Quick Start

```bash
# 1. Copy env file
cp .env.example .env

# 2. Start PostgreSQL
make docker-up

# 3. Wait a moment, then run migrations
make migrate-up

# 4. Start the API server
make dev
```

The API will be available at `http://localhost:8080`.

## API Endpoints

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | /health | No | Health check |
| POST | /api/v1/auth/login | No | Login |
| POST | /api/v1/auth/refresh | No | Refresh token |
| POST | /api/v1/tenants | No | Register tenant |
| GET | /api/v1/tenants/{id} | Yes | Get tenant |
| POST | /api/v1/users | Yes | Create user |
| GET | /api/v1/users | Yes | List users |
| POST | /api/v1/branches | Yes | Create branch |
| GET | /api/v1/branches | Yes | List branches |
| POST | /api/v1/devices/register | Yes | Register device |
| POST | /api/v1/devices/heartbeat | Yes | Device heartbeat |
| POST | /api/v1/products | Yes | Create product |
| PUT | /api/v1/products/{id} | Yes | Update product |
| GET | /api/v1/products | Yes | List products |
| GET | /api/v1/inventory | Yes | List branch inventory |
| POST | /api/v1/inventory/adjust | Yes | Adjust stock |
| POST | /api/v1/sync/events | Yes | Ingest sync events |
| GET | /api/v1/sales | Yes | List sales |
| GET | /api/v1/reports/daily-summary | Yes | Daily sales summary |
| GET | /api/v1/subscription | Yes | Get subscription |
| PUT | /api/v1/subscription | Yes | Update subscription |

## Project Structure

```
cmd/api/                    - Application entrypoint
internal/
  config/                   - Configuration loading
  domain/                   - Domain models
  types/                    - Shared types (errors, pagination)
  auth/                     - JWT and password hashing
  repository/               - Database access layer
  service/                  - Business logic
  http/
    handlers/               - HTTP request handlers
    middleware/              - Auth, logging, recovery middleware
    response/               - JSON response helpers
    router.go               - Route definitions
  platform/
    db/                     - Database connection
    logger/                 - Structured logging
    id/                     - UUID generation
    timeutil/               - Time utilities
migrations/                 - SQL migration files
```

## Development

```bash
# Run tests
make test

# Build binary
make build

# Create a new migration
make migrate-create

# Roll back last migration
make migrate-down
```

## Configuration

All configuration is via environment variables. See `.env.example` for available options.

## Architecture

- Modular monolith with clean separation of concerns
- Multi-tenant with row-level tenant isolation
- Repository pattern for data access
- JWT-based authentication with role-based access control
- Subscription-based feature gating
- Idempotent sync event ingestion from offline POS clients
