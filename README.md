# Gin backend

Product catalog REST API in Go/Gin. It is the Go half of a thesis benchmark comparing Spring Boot with Go/Gin.
It offers **the same endpoints and the same business behaviour** as the reference implementation in
[`../spring-boot-backend`](../spring-boot-backend), written the way a Go/Gin service is normally written.
A functional parity test (`parity/`) checks this against the running reference.

**Stack:** Go 1.27 · Gin 1.12 · pgx v5 (pgxpool) · shopspring/decimal · PostgreSQL 18 · Prometheus client

## Equivalence policy

**Held equal** (what the benchmark compares):

- Endpoints, status codes, JSON fields, the paging envelope and the `Location` header on create.
- Error responses: RFC 9457 problem details (`application/problem+json`) with the same `title`, `detail` and
  `errors` map for business and validation errors.
- Validation rules and messages.
- Database work per request: the same queries and the same number of statements. Reads run in a read-only
  transaction, and delete is one `DELETE` checked by its row count. The count query is skipped when the page
  is partial, and a `PUT` that changes nothing sends no `UPDATE`, as in the reference.
- Resource limits: a pool of 20 connections (5 kept idle), a 5 s wait for a free connection and then a 500,
  20 s graceful shutdown, and the container CPU/memory settings.

**Intentionally idiomatic** (each framework does it its own way):

- Plain `net/http` server, `c.JSON` responses, `c.ShouldBindJSON` + validator tags, plain SQL with explicit
  transactions, `shopspring/decimal`, `log/slog` JSON logs, and Prometheus client metrics.
- How bodies are framed on the wire, header details, keep-alive handling, and Postgres pool internals are
  whatever Go and pgx do by default.

## Run locally

```bash
docker compose up -d          # Postgres 18, seeded from ../spring-boot-backend/db/init (10 000 categories, 500 000 products)
go run ./cmd/api
```

To reset the data: `docker compose down -v`. Both backends' `compose.yaml` files use the same `postgres-db` container
name and port, so run only one of them at a time.

## Docker

```bash
docker build -t gin-backend .
docker run -p 8080:8080 -e DB_HOST=<postgres-host> --cpus=2 --memory=512m gin-backend
```

The benchmark limits are 2 CPUs and 512 MB, the same as for the reference:

- **CPU:** `GOMAXPROCS` is left at Go's default, which follows the container's CPU quota (Go 1.25+). Under
  `--cpus=2` it is 2, the same number of processors the JVM sees.
- **Memory:** the image sets `GOMEMLIMIT=384MiB`, 75 % of 512 MB, like the reference's `-XX:MaxRAMPercentage=75.0`.

Override either with `-e`. The image is distroless; the container health check runs `gin-backend healthcheck`,
which probes `/health/readiness`.

## Structure

Standard `cmd/` + `internal/` layout, packages by layer. Gin is imported only by `handler`, `middleware`,
`router` and `cmd/api`; the business logic and error types do not depend on the web framework.

| Package | Role |
| :--- | :--- |
| `cmd/api` | Wiring (constructor injection), HTTP server, graceful shutdown |
| `internal/router` | The Gin engine: middleware chain and the complete route table |
| `internal/handler` | Gin handlers: parameter and body binding, responses. Declares the service interface it calls |
| `internal/middleware` | Gin middleware: problem-details error rendering, panic recovery, metrics, request logging |
| `internal/service` | Business rules and transaction boundaries; declares the store interfaces it needs |
| `internal/repository` | Plain SQL over pgx; `DB` runs functions in read-only / read-write transactions |
| `internal/dto` | Request/response types, validation tags and messages |
| `internal/entity` | Row types |
| `internal/apperror` | Error types (no HTTP dependency) |
| `internal/observability` | Logger and Prometheus registry setup |
| `internal/config` | Environment configuration |

## API

| Method | Path | Success | Errors |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/products/{id}` | 200 | 400, 404 |
| `GET` | `/api/products?page=1&size=50` | 200 | 400 |
| `GET` | `/api/categories/{id}/products?page=1&size=50` | 200 (items include `categoryName`) | 400, 404 |
| `POST` | `/api/products` | 201 + `Location` | 400, 415 |
| `PUT` | `/api/products/{id}` | 200 | 400, 404, 415 |
| `DELETE` | `/api/products/{id}` | 204 | 400, 404 |

`page` is 1-based (default 1), `size` is 1–200 (default 50).

**Monitoring:** `/health` (with database check), `/health/readiness`, `/health/liveness`, `/metrics`:

- `http_server_requests_seconds{method,route,status}` histogram
- `pgxpool_*` pool gauges and counters (acquired/idle/total/max connections, acquisitions, waits, cancellations)
- `go_*` and `process_*` runtime metrics

## Configuration

Same variable names and defaults as the reference:

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SERVER_PORT` | `8080` | HTTP port |
| `DB_HOST` / `DB_PORT` / `DB_NAME` | `localhost` / `5432` / `postgres-db` | Database location |
| `DB_USER` / `DB_PASSWORD` | `postgres` / `postgres` | Database credentials |
| `DATABASE_URL` | – | Overrides all `DB_*` settings |
| `DB_POOL_MAX_SIZE` / `DB_POOL_MIN_IDLE` | `20` / `5` | Pool size (connection wait fixed at 5 s) |
| `LOG_LEVEL` | `INFO` | Set `WARN` for benchmark runs; the request-log middleware is then not installed |
| `GIN_MODE` | `release` | Gin mode |
| `GOMAXPROCS` / `GOMEMLIMIT` | CPU quota / `384MiB` | Go runtime (see Docker) |

Variables come from the environment only; `.env.example` lists them.

## Tests

```bash
go test ./...
```