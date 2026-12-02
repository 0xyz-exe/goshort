# Technical Stack

- Go 1.27, `net/http` method-aware `ServeMux`, `database/sql`, `html/template`, `crypto/rand`, `log/slog`.
- SQLite driver: `modernc.org/sqlite v1.64.0`, pure Go, avoids CGO.
- Embedded vanilla HTML/CSS/JS; no frontend build pipeline.
- SQLite WAL, 5-second busy timeout, one DB connection, parameterized queries.
- Local Go runtime absent at initial setup; Go 1.27.4 Docker image available for reproducible commands.
- Single-process modular monolith. No ORM, router framework, Redis, or external API.
