# GoShort

**Shorten links. Simplify sharing.**

A beginner-friendly URL shortener written in Go, using the standard HTTP server, SQLite, and a small vanilla-JavaScript interface.

> GoShort is an implemented, tested beginner project. It runs locally or in Docker; it is not a public hosted service.

## Project preview

![GoShort full-page desktop preview](docs/screenshots/preview.png)

| Desktop | Mobile |
|---|---|
| ![Desktop](docs/screenshots/homepage-desktop.png) | ![Mobile](docs/screenshots/homepage-mobile.png) |

### Light theme
![Light theme](docs/screenshots/homepage-light.png)

### Shortened-link result
![Shortened-link result](docs/screenshots/shorten-result.png)

### Link management and redirect analytics
![Link management and redirect analytics](docs/screenshots/link-management.png)
![Redirect analytics](docs/screenshots/analytics.png)

Screenshots are genuine local Playwright captures at 1440px and 390px. Management credentials are replaced with explicit redaction text. `analytics.png` shows per-link redirect-request counts in the management dialog, not a separate dashboard.

## Features

- Shorten HTTP(S) URLs; generate random codes or choose a custom alias.
- SQLite persistence, expiring links, disable/delete operations.
- One-time bearer management token; only its SHA-256 hash is stored.
- Temporary redirects, redirect count, bounded TTL cache, request rate limit.
- Dark/light themes with a saved preference; responsive mobile layout.
- Create, open, copy, clear, and manage links from the browser. Token-protected dialog shows redirect requests; disable/delete actions require no account.
- Server-rendered home page; static CSS and JavaScript.
- Security headers, bounded JSON bodies, structured request logs, health/readiness endpoints.

## Requirements

Go 1.27.4 or later. SQLite driver: `modernc.org/sqlite` (pure Go, no CGO). Docker optional. The local shell used during initial development has no Go binary; `docker run golang:1.27.4` is available for Go commands.

## Run locally

```sh
cp .env.example .env
# The Go process does not load .env files. Export variables in your shell, or use Compose.
go mod tidy
go test ./...
go run .
```

Open http://localhost:8080. Environment variables are read directly by the application; `.env` is a template only. Docker Compose loads its configured environment file.

## Docker

```sh
docker compose up --build -d
docker compose logs -f
docker compose down
```

SQLite resides in the named `goshort-data` volume. Do not use `down -v` unless deleting that database is intended. Single instance only: local cache and SQLite are not shared across replicas.

## API

`POST /api/v1/links` creates a link. It returns a management token once. Keep it private and send it in an `Authorization` header for link management.

```sh
curl -i http://localhost:8080/api/v1/links \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/articles/go","custom_alias":"go-guide"}'

curl -i http://localhost:8080/s/go-guide
# Paste the one-time management token returned by link creation:
export TOKEN='<paste-token-here>'
curl -i http://localhost:8080/api/v1/links/go-guide/stats -H "Authorization: Bearer $TOKEN"
curl -i -X PATCH http://localhost:8080/api/v1/links/go-guide -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"active":false}'
curl -i -X DELETE http://localhost:8080/api/v1/links/go-guide -H "Authorization: Bearer $TOKEN"
```

`GET /api/v1/stats` returns aggregate active link and click totals. `GET /api/v1/links/{code}` returns authorized link details. Expired links return 410. Redirects are 302. Counts measure redirect requests, not unique people.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `APP_HOST` | `127.0.0.1` | Bind host |
| `APP_PORT` | `8080` | HTTP port |
| `APP_BASE_URL` | `http://localhost:8080` | Trusted short-link origin; never derived from Host |
| `DATABASE_PATH` | `./data/goshort.db` | SQLite database path |
| `CACHE_TTL` | `5m` | Cache lifetime |
| `CACHE_MAX_ENTRIES` | `10000` | Cache bound |
| `RATE_LIMIT_PER_MINUTE` | `30` | Create requests per client address |

## Security and limitations

URL validation checks syntax and HTTP(S) scheme; it does not establish destination safety. Redirect services can be abused for phishing. No server-side destination fetches, IP collection, accounts, or unique visitor tracking. Creation rate limiting is process-local and trusts `RemoteAddr`; reverse-proxy deployment requires careful network isolation. Management bearer tokens are not in query strings or logs. Cache lookups recheck active/expiry state in SQLite before redirect. The in-memory cache and rate limiter are per-process; use one instance. There is no abuse-reporting/moderation workflow yet, so public internet deployment is not recommended without one.

## Architecture

```mermaid
flowchart LR
 Browser --> HTTP[Go net/http ServeMux]
 HTTP --> H[Handlers and middleware]
 H --> Cache[Bounded TTL cache]
 H --> SQL[database/sql]
 SQL --> DB[(SQLite WAL)]
 HTTP --> UI[Embedded HTML CSS JS]
```

SQLite is source of truth. Cache stores only destination URLs; mutations invalidate under a synchronization gate. Redirect counts update atomically in SQLite. The process serializes DB connections for SQLite simplicity; WAL and busy timeout improve local behavior, not horizontal scaling.

## Development checks

Automated Chromium E2E and axe-core WCAG 2.1 A/AA scans are included. These automated checks do not replace manual accessibility review.

```sh
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
go test -cover ./...
go build -o goshort .
```

## License

MIT. See [LICENSE](LICENSE).
