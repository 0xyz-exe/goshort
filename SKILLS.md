## Verified GoShort Practices

- Native Go HTTP: use `net/http` ServeMux, small handlers, bounded JSON bodies, consistent error envelopes, and `httptest` integration tests.
- SQLite: use `database/sql`, parameterized statements, uniqueness constraints, explicit migrations, UTC timestamps, WAL, and bounded busy timeout.
- Link management: generate codes/tokens with `crypto/rand`; store only bearer-token hashes; never place tokens in URLs or logs.
- Cache correctness: cap entries and TTL; SQLite stays authoritative; synchronize cache invalidation with mutations; test expiry, eviction, invalidation, and concurrent access.
- Verification: format, unit/integration tests, race detection, vet, coverage, build, `govulncheck`; explicitly report skipped gates.
- Browser E2E: exercise create, validation, keyboard/mobile paths; capture actual app screenshots; inspect for secrets before publication.
- Public shortener operations: syntax validation cannot guarantee destination safety; establish abuse-reporting/takedown operations before public deployment.

Practices reflect this implementation and local checks; validate current tools and versions when reusing them.

# Reusable Engineering Notes

These notes summarize implemented patterns, not separately installed Hermes skills.

- Serve API and embedded UI using Go's method-aware `net/http.ServeMux`.
- Use `database/sql`, parameterized queries, SQLite constraints, and atomic increment statements.
- Generate bearer secrets with `crypto/rand`; persist a one-way hash and return the secret once.
- Cache only nonsensitive lookup data; cap TTL by entity expiry. Serialize redirects against management mutations to prevent stale cache repopulation/races.
- Test authorization, expiration, redirect counting, capacity, and concurrency using an isolated temporary SQLite database and Go's race detector.

See `SECURITY.md` for limits and `TASK.md` for verification status.