# chat-service

Generated HTTP service (`github.com/kaungmyathan22/golang-chat-service`).

## Run locally

```bash
make tidy
make run
```

## Docker Compose

```bash
docker compose -f compose.yaml up --build
```

## Features

- Database: PostgreSQL (pgx)
- Cache: Redis
- Queue: Redis + workers
- Observability: OTel Prometheus metrics structured logs (zap)
