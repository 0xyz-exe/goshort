# Security notes

## Threat model
Assets: destination URL, link mapping, one-time management bearer, SQLite file. Actors: anonymous creator, redirect visitor, token holder, deployment operator. Trust boundaries: HTTP client→handler, handler→SQLite/cache, proxy→server. Principal risks: phishing redirects, alias guessing, token theft, abuse traffic, stale-state race, malformed input.

## Implemented controls
- Strict absolute HTTP/HTTPS URL parsing; reject embedded credentials, whitespace, unsupported schemes, overlong URLs. No destination fetches.
- `crypto/rand` codes and 32-byte management tokens; SHA-256 hash persisted, bearer header required for mutation/detail.
- Parameterized SQL, unique code constraint, atomic counter increment, bounded request bodies, JSON type/schema checks.
- Cache bound/TTL, expiration capped by link expiry, mutation invalidation; redirect rechecks active/expiry under a synchronization gate.
- Trusted configured base URL; no Host-derived short links. Server timeouts, security headers/CSP, panic recovery, structured logs without tokens or destination data.
- Basic process-local create rate limit; no IP address persisted.

## Known limitations
- URL syntax does not establish destination reputation or safety. Open redirects may facilitate phishing; do not expose publicly without abuse controls and takedown/report process.
- Rate limiter is process-local and based on `RemoteAddr`; behind proxies, use network-level trusted proxy configuration before changing client identity logic.
- Management tokens are bearer credentials; shown only on creation, not recoverable. Use HTTPS in any remote environment.
- Single process/instance assumed. Cache and limiter are not distributed. SQLite file requires protected persistent storage and backups.
- No CSRF-sensitive cookie auth; token is explicit API bearer. Browser page only creates links and receives token in the creation response. Restrict sharing and protect displayed token.
- No HSTS: deployment may terminate TLS upstream; add only once HTTPS-only deployment is enforced.

## Reporting
Do not include secrets in issues. Contact repository maintainers privately with reproducible steps and impact. Public deployment remains blocked until abuse controls and operational practices are defined.
