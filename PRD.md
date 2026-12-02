# Product Requirements — GoShort

## Outcome
Provide a small, self-hostable URL shortener demonstrating native Go HTTP, SQLite persistence, safe management, a responsive web form, and a bounded process-local cache.

## Users and scope
Local developers and learners. MVP includes HTTP(S) validation, random/custom codes, optional UTC expiration, redirect counts, per-link token management, disable/delete, JSON API, basic web form, health checks. Out of scope: accounts, destination previews, unique visitor analytics, distributed cache, multi-instance operation, moderation console.

## Requirements
- Create links with valid absolute HTTP(S) destination, no userinfo, 2,048-character cap. Custom alias 3–32 alphanumeric/underscore/hyphen characters, non-reserved, unique.
- Generate code and 256-bit random management token. Store token hash only; return plaintext token at creation only. Use Bearer authorization for link detail, stats, patch, delete.
- Redirect active, unexpired links using 302. Expired links 410; unknown/disabled links 404. Increment click count atomically.
- Optional expiration must be future RFC3339 UTC-normalized; cache lifetime may not exceed expiry. Mutations invalidate cache.
- API errors use `{error:{code,message}}`; JSON bodies are bounded and reject unknown fields.
- Serve web form, copy/open result, aliases, expiry, health/readiness.

## Acceptance
1. App builds and starts with validated config and persistent SQLite.
2. Create, duplicate, authorized/unauthorized management, redirect, expiration, disabled state tested.
3. Cache is bounded, expires, safely invalidates; race checks pass.
4. UI works on mobile/desktop with keyboard focus, labels, reduced-motion, and error announcements.
5. Docs accurately describe tested behaviors and limitations.

## Risks
Redirect phishing, lost one-time token, proxy/IP rate-limit trust, single-instance cache, expiration / mutation races. Public deployment needs abuse reporting/moderation and trusted proxy policy.

## Status
Implemented source, tests, UI, and docs; runtime verification and external publication remain pending. See TASK.md for actual gate status.
