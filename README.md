# Go Gin Production Boilerplate (`go-template`)

A modern, clean-architecture **Go** REST API boilerplate built with the **Gin** framework, following idiomatic Go best practices, dependency injection, structured observability, and production-ready infrastructure integrations.

---

## Features

- **Framework & Routing**: [Gin](https://github.com/gin-gonic/gin) with versioned routes (`/api/v1`), custom `404`/`405` handlers, and request validation (`validator/v10`).
- **Clean Architecture**: Layered separation (`Transport/Handler` -> `Service` -> `Repository` + `Domain`) using standard Go project layout (`cmd/`, `internal/`, `pkg/`, `migrations/`, `configs/`).
- **Complete CRUD Feature**: `Items` CRUD with pagination, search & status filtering, soft deletes, Redis cache-aside + invalidation, and Kafka event publishing.
- **Database & Migrations**: PostgreSQL via `sqlx` + `pgx/v5`, with embedded SQL migrations (`golang-migrate/migrate/v4`) runnable automatically at startup or via dedicated CLI (`cmd/migrate`).
- **Redis Cache**: `go-redis/v9` store abstraction with graceful Noop fallback when disabled.
- **Kafka Messaging**: `segmentio/kafka-go` producer and consumer group with automatic `X-Correlation-ID` header propagation and Prometheus event metrics.
- **Background Scheduler / Cron Jobs**: `robfig/cron/v3` scheduler with panic recovery, overlap protection, per-run correlation IDs, structured logging, and graceful shutdown.
- **Authentication & Authorization**: JWT access & refresh tokens (`golang-jwt/jwt/v5`), `bcrypt` password hashing, and Role-Based Access Control (`RequireRoles`).
- **Middleware Stack**:
  - `Correlation`: extracts/generates `X-Correlation-ID` and `X-Request-ID`
  - `Recovery`: panic recovery with stack trace logging & clean 500 JSON response
  - `Logger`: structured `log/slog` access logging with latency & correlation ID
  - `SecurityHeaders` & `CORS`: configurable cross-origin & HTTP security headers
  - `Metrics`: Prometheus HTTP request count, latency histogram, and in-flight gauge
  - `RateLimiter`: per-IP token bucket rate limiting
  - `Idempotency`: Redis-backed `Idempotency-Key` replay & concurrent-request lock (`409 Conflict`)
  - `Authenticate` & `RequireRoles`: JWT verification & RBAC
- **External API Integration**: Resilient outbound HTTP client (`pkg/httpclient`) with timeouts, exponential backoff retries on 5xx/network errors, and automatic correlation/request header propagation.
- **Structured Logging & Metrics**: Go standard `log/slog` (JSON/Text with auto context attributes) + Prometheus `/metrics` endpoint.
- **Centralized Error Handling**: Typed `AppError` with machine-readable error codes, validation field details, and consistent JSON response envelopes.
- **Ready to Run**: Multi-stage `Dockerfile`, `docker-compose.yml` (PostgreSQL 16, Redis 7, Apache Kafka KRaft), `Makefile`, and comprehensive unit tests (`-race`).

---

## Project Structure

```text
.
├── cmd/
│   ├── api/                    # Main HTTP API server entrypoint (graceful shutdown)
│   └── migrate/                # Standalone DB migration CLI
├── configs/
│   └── config.yaml             # Default YAML configuration
├── internal/
│   ├── config/                 # Viper config loader (YAML + APP_* env overrides)
│   ├── domain/                 # Core entities & repository interfaces (User, Item)
│   ├── infrastructure/
│   │   ├── cache/              # Redis store & Noop fallback
│   │   ├── database/           # PostgreSQL connection pool & embedded migration runner
│   │   ├── messaging/          # Kafka producer, consumer & Noop publisher
│   │   └── scheduler/          # Cron job scheduler
│   ├── integration/
│   │   └── externalapi/        # Sample outbound REST API client
│   ├── repository/             # PostgreSQL implementations (sqlx)
│   ├── service/                # Business logic (AuthService, ItemService)
│   └── transport/
│       └── http/
│           ├── handler/        # Gin HTTP handlers (Health, Auth, Item)
│           ├── middleware/     # Correlation, Logger, Recovery, CORS, Metrics, RateLimit, Idempotency, Auth/RBAC
│           └── router.go       # Gin engine & route registration
├── migrations/                 # Embedded SQL up/down migration files
├── pkg/
│   ├── apperror/               # Typed application errors & HTTP status mapping
│   ├── header/                 # Standard HTTP header constants & context helpers
│   ├── helper/                 # Generics (Ptr/Deref), pagination, bcrypt, slugify, random
│   ├── httpclient/             # Resilient outbound HTTP client with retry & header propagation
│   ├── jwt/                    # JWT access/refresh token manager
│   ├── logger/                 # Context-aware slog initializer
│   ├── metrics/                # Prometheus metric collectors
│   └── response/               # Standard JSON API response envelope
├── .env.example
├── docker-compose.yml
├── Dockerfile
├── Makefile
└── README.md
```

---

## Quick Start

### 1. Start Infrastructure Dependencies

Start PostgreSQL, Redis, and Kafka locally using Docker Compose:

```bash
make docker-up
```

### 2. Configure the Application

Review [configs/config.yaml](configs/config.yaml) or export environment variable overrides prefixed with `APP_` (see [.env.example](.env.example)).

### 3. Run Database Migrations

Migrations run automatically when `database.auto_migrate: true`. You can also run them manually:

```bash
make migrate-up
```

### 4. Start the API Server

```bash
make run
```

The server starts on `http://localhost:8080`.

Verify health and metrics:

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
curl http://localhost:8080/metrics
```

---

## Configuration

Configuration is loaded from `configs/config.yaml` via [Viper](https://github.com/spf13/viper) and can be overridden with environment variables using the `APP_` prefix (replace `.` with `_`):

| YAML Key | Env Variable | Default | Description |
| :--- | :--- | :--- | :--- |
| `app.env` | `APP_APP_ENV` | `development` | Environment (`development`, `production`) |
| `http.port` | `APP_HTTP_PORT` | `8080` | HTTP server port |
| `log.level` | `APP_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `log.format` | `APP_LOG_FORMAT` | `json` | `json` or `text` |
| `database.dsn` | `APP_DATABASE_DSN` | `postgres://...` | PostgreSQL connection string |
| `database.auto_migrate` | `APP_DATABASE_AUTO_MIGRATE` | `true` | Run SQL migrations on startup |
| `redis.enabled` | `APP_REDIS_ENABLED` | `true` | Enable Redis caching & idempotency |
| `redis.addr` | `APP_REDIS_ADDR` | `localhost:6379` | Redis address |
| `kafka.enabled` | `APP_KAFKA_ENABLED` | `false` | Enable Kafka producer & consumer |
| `kafka.brokers` | `APP_KAFKA_BROKERS` | `localhost:9092` | Kafka broker addresses |
| `jwt.secret` | `APP_JWT_SECRET` | *(change in prod)* | HMAC signing secret |
| `scheduler.enabled` | `APP_SCHEDULER_ENABLED` | `true` | Enable background cron scheduler |
| `rate_limit.enabled` | `APP_RATE_LIMIT_ENABLED` | `true` | Enable per-IP rate limiting |
| `idempotency.enabled` | `APP_IDEMPOTENCY_ENABLED` | `true` | Enable `Idempotency-Key` middleware |

---

## API Reference

### System & Observability

| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Public | Liveness probe |
| `GET` | `/ready` | Public | Readiness probe (checks PostgreSQL & Redis) |
| `GET` | `/metrics` | Public | Prometheus metrics scrape endpoint |

### Authentication & Authorization

| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/auth/register` | Public | Register a new user and return JWT pair |
| `POST` | `/api/v1/auth/login` | Public | Authenticate user and return JWT pair |
| `POST` | `/api/v1/auth/refresh` | Public | Rotate tokens using a refresh token |
| `GET` | `/api/v1/auth/me` | Bearer JWT | Get current authenticated user profile |
| `GET` | `/api/v1/admin/users` | Bearer JWT (`admin`) | Paginated list of all users (RBAC protected) |

### Items CRUD & External API Integration

| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/items` | Bearer JWT | List items (`?page=1&per_page=20&search=&status=`) |
| `GET` | `/api/v1/items/:id` | Bearer JWT | Get item by ID (Redis cache-aside) |
| `POST` | `/api/v1/items` | Bearer JWT | Create item (supports `Idempotency-Key`, publishes Kafka event) |
| `PUT` | `/api/v1/items/:id` | Bearer JWT | Update item (invalidates cache, publishes Kafka event) |
| `DELETE` | `/api/v1/items/:id` | Bearer JWT | Soft-delete item (invalidates cache, publishes Kafka event) |
| `GET` | `/api/v1/integrations/posts/:id` | Bearer JWT | Fetch sample resource from configured external REST API |

### Example Requests

**Register:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","password":"password123"}'
```

**Create an Item (with Correlation ID & Idempotency Key):**
```bash
curl -X POST http://localhost:8080/api/v1/items \
  -H "Authorization: Bearer <ACCESS_TOKEN>" \
  -H "Content-Type: application/json" \
  -H "X-Correlation-ID: trace-abc-123" \
  -H "Idempotency-Key: create-item-001" \
  -d '{"sku":"KB-001","name":"Mechanical Keyboard","description":"Tactile","price":1250000,"stock":20}'
```

---

## Headers, Correlation ID & Idempotency

### Correlation & Request IDs
- Incoming `X-Correlation-ID` and `X-Request-ID` headers are extracted (or generated as UUIDv4 when omitted).
- Both are echoed in HTTP response headers, attached to `context.Context`, automatically injected into every `slog` log line, forwarded to outbound HTTP requests (`pkg/httpclient`), and attached to Kafka message headers.

### Idempotency
- For mutating requests (`POST`, `PUT`, `PATCH`), clients may supply an `Idempotency-Key` header.
- The first request acquires a short-lived Redis lock (`SETNX`) to prevent concurrent duplicates (returning `409 Conflict` if still in flight).
- Once completed (non-5xx), the status code and JSON body are cached in Redis for `idempotency.ttl`.
- Subsequent retries with the same `Idempotency-Key` immediately replay the cached response with `X-Idempotent-Replayed: true`.

---

## Standard Response & Error Format

**Success Response:**
```json
{
  "success": true,
  "message": "item fetched",
  "data": {
    "id": "b1f2c3...",
    "sku": "KB-001",
    "name": "Mechanical Keyboard",
    "price": 1250000,
    "stock": 20,
    "status": "active"
  },
  "correlation_id": "trace-abc-123",
  "timestamp": "2026-12-26T13:50:00Z"
}
```

**Error / Validation Response:**
```json
{
  "success": false,
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "request validation failed",
    "details": [
      {
        "field": "email",
        "message": "must be a valid email address"
      }
    ]
  },
  "correlation_id": "trace-abc-123",
  "timestamp": "2026-12-26T13:50:00Z"
}
```

---

## Testing & Commands

Run all unit tests with the Go race detector:

```bash
make test
```

Generate test coverage report:

```bash
make test-cover
```

All Makefile commands:

```bash
make help
```
