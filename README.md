# chat-service

HTTP API and real-time WebSocket chat built with Go. Includes a small demo UI under `public/`, PostgreSQL persistence for users and migrations, Redis for cache and task queues, Prometheus metrics, structured logging (Zap), and optional OpenTelemetry tracing.

## Requirements

- Go 1.22 or newer
- PostgreSQL16+ (or use Docker Compose)
- Redis 7+ (or use Docker Compose)

## Quick start

1. Clone the repository and enter the project directory.

2. Start Postgres and Redis (optional if you already run them locally):

   ```bash
   make deps
   ```

   This runs `docker compose up -d` using [`compose.yaml`](compose.yaml) (Postgres, Redis, and optionally the `app` service).

3. Create a `.env` file at the project root (optional; see [Configuration](#configuration)). The app loads it via [`godotenv`](https://github.com/joho/godotenv). Example:

   ```env
   DB_AUTO_MIGRATE=true
   DB_HOST=localhost
   DB_PORT=5432
   DB_USER=postgres
   DB_PASSWORD=your_password
   DB_NAME=chat_service
   REDIS_ADDR=localhost:6379
   OTEL_ENABLED=false
   ```

   Align `DB_*` with your Postgres instance. If you use the Compose file as written, use `DB_PASSWORD=admin` and `DB_NAME=chat_service`.

4. Run the server:

   ```bash
   make tidy
   make run
   ```

5. Open a browser at [http://localhost:8080](http://localhost:8080) for the chat demo, or use the API and WebSocket endpoints below.

### Run everything in Docker

Build and run the app container with dependencies:

```bash
docker compose up --build
```

The `app` service expects Postgres and Redis as defined in `compose.yaml`. The image copies `migrations/` and `public/` into the container so migrations and static files work without extra mounts.

## Configuration

Environment variables are read at startup. Common options:

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_HOST` | `localhost` | Postgres host |
| `DB_PORT` | `5432` | Postgres port |
| `DB_USER` | `postgres` | Postgres user |
| `DB_PASSWORD` | `postgres` | Postgres password |
| `DB_NAME` | `chat-service` | Database name (must match `DefaultConfig` app name if unset) |
| `DB_SSLMODE` | `disable` | Postgres `sslmode` |
| `DB_AUTO_MIGRATE` | `false` | Run SQL files in `./migrations` on startup |
| `REDIS_ADDR` | `localhost:6379` | Redis address (cache + queue) |
| `REDIS_PASSWORD` | *(empty)* | Redis password |
| `LOG_LEVEL` | `info` | Log level |
| `OTEL_ENABLED` | `true` | Enable OTLP trace export |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | OTLP gRPC endpoint |
| `APP_ENV` | `development` | Application environment label |

The HTTP server listens on port **8080** by default (`cfg.Server.Port` in code).

## API

Base URL: `http://localhost:8080`

### Health and metrics

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health/live` | Liveness |
| GET | `/health/ready` | Readiness (DB, cache, queue) |
| GET | `/metrics` | Prometheus metrics |

### Users (REST)

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/users` | Create user |
| GET | `/api/v1/users` | List users |
| GET | `/api/v1/users/{id}` | Get user by ID |

### Chat (HTTP)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/chat/rooms/{room}/history` | Recent messages for a room (in-memory hub) |
| GET | `/api/v1/chat/rooms/{room}/stats` | `active_users` in that room (WebSocket connections) |

Query `history` with optional `?limit=` (default 50, max 200).

### Presence (HTTP)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/chat/presence/users` | All connected clients |
| GET | `/api/v1/chat/presence/users/{id}` | Presence for a client UUID |
| GET | `/api/v1/chat/presence/rooms/{room}/users` | Room-oriented presence summary |

### WebSocket

- **URL:** `ws://localhost:8080/ws/{room}` (or `wss://` when TLS terminates in front of the app).
- **Query:** `username` — display name (optional; defaults to `Anonymous` on the server if omitted).

Inbound JSON (client → server):

```json
{
  "room_id": "general",
  "message": "Hello",
  "username": "Ada"
}
```

Outbound messages are JSON objects with `room_id`, `message`, `username`, and `created_at` (RFC3339-style times as serialized by Go).

### Static files

Routes under `/` that are not matched by the API are served from `./public` (e.g. `index.html`).

## WebSocket and room counts

`active_users` is the number of **open WebSocket connections** currently joined to that room (not necessarily unique human users). Each browser tab is one connection.

## Database migrations

SQL files in [`migrations/`](migrations/) are applied in filename order when `DB_AUTO_MIGRATE=true`. Ensure `DB_NAME` and credentials point at the database you intend to migrate.

## Makefile

| Target | Description |
|--------|-------------|
| `make deps` | `docker compose up -d` |
| `make run` | `go run ./cmd/server` |
| `make tidy` | `go mod tidy` |
| `make test` | `go test ./...` |

## Project layout (high level)

- `cmd/server` — HTTP entrypoint and routing
- `internal/handler` — REST and WebSocket handlers
- `internal/websocket` — Hub, client pumps, broadcast- `internal/config` — Environment-based configuration
- `internal/database` — Postgres pool and migration runner
- `internal/cache`, `internal/queue` — Redis
- `internal/service`, `internal/repository`, `internal/worker` — Users and background work
- `migrations` — SQL migrations
- `public` — Demo chat UI

## License

Add your license here if applicable.
