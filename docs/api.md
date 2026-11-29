# PiMed HTTP API — v0 (base, authentication, access control, features)

Shared contract between the Go backend (`backend/`) and the SvelteKit SPA (`frontend/`).
All endpoints live under `/api`. Bodies are JSON, field names are **camelCase**.

## Conventions

- Errors: non-2xx responses carry `{"error": "<human readable message>"}`.
- Every non-GET request **must** send `Content-Type: application/json` (body may be `{}`);
  otherwise the server answers `415`. Together with the `SameSite=Strict` cookie this is the
  CSRF defence.
- Request bodies are limited to 1 MiB (`413`); unknown fields are rejected (`400`). A JSON
  request body must arrive within 10 s, otherwise `408`.
- A known `/api` path called with the wrong method answers
  `405 {"error":"method not allowed"}` with an `Allow` header (this check comes before the
  `415` Content-Type check). Unknown `/api` paths answer `404`.
- `503 {"error":"server busy, try again"}` (with `Retry-After`) means the server is
  temporarily overloaded with password hashing (login, setup, user creation, password changes);
  retry shortly.
- Security headers: every response carries `X-Content-Type-Options: nosniff`,
  `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`. API responses add
  `Cache-Control: no-store` and `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`.
  SPA responses carry `Content-Security-Policy: default-src 'self'; script-src 'self' 'sha256-…';
  style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:;
  connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self';
  frame-ancestors 'none'`, where the `sha256-…` hashes cover the inline bootstrap script of the
  built `index.html` (computed by the server at startup; SvelteKit also emits the same policy as a
  `<meta>` tag, see `kit.csp` in `frontend/svelte.config.js`).
- Auth is a session cookie named `pimed_session` (`HttpOnly`, `SameSite=Strict`, `Path=/`,
  `Secure` unless `PIMED_COOKIE_SECURE=false`). The browser handles it; the SPA never reads it.

### User object

```json
{ "id": 1, "username": "alice", "role": "admin", "createdAt": "2026-11-14T19:40:00Z", "disabled": false }
```

- `role` is `"admin"` or `"user"`.
- `disabled`: a disabled account cannot sign in (login answers the same `401` as wrong
  credentials) and its sessions are rejected with `401` and deleted.
- `username`: 3–32 chars, `[a-zA-Z0-9_.-]`, unique **case-insensitively** (stored lowercased).
- `password`: 8–128 characters (any characters). Never returned.

## First-run setup

The very first account becomes **admin**. Creating it requires a one-time **setup code**, so
that only someone with access to the server can claim it. Once any user exists, setup is
closed forever; further accounts are created by an admin.

While no user exists, the server ensures a setup code at startup: it reads it from
`PIMED_SETUP_CODE_FILE` or generates a new one (60 random bits, `XXXX-XXXX-XXXX` in Crockford
base32: digits and uppercase letters without `I`, `L`, `O`, `U`) and writes it there with mode
`0600`. Reusing the file keeps the code stable across restarts. The code is also logged
(`setup code required to create the first admin`, with the file path); `install.sh` prints it.
After a successful setup the file is deleted. The log line is written even with
`PIMED_LOG_LEVEL=error`.

| Method | Path | Auth | Request | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/setup/status` | none | – | `200 {"needsSetup": true}` | – |
| POST | `/api/setup` | none | `{"setupCode","username","password"}` | `201 {"user": User}` + session cookie (logged in) | `400` validation, `403 {"error":"invalid setup code"}`, `409` setup already completed, `429` too many attempts (with `Retry-After`), `503` busy |

`POST /api/setup` checks, in order: body (`400`/`408`/`413`), setup closed (`409`, even
without a code or when rate limited), setup code (`403`; case, spaces and dashes are ignored;
constant-time comparison), input validation (`400`). Wrong codes count as failures of the
client IP in the login rate limit (see below), so guessing ends in `429`.

Setup must be race-safe: two concurrent requests can never both create a first admin.

## Authentication

| Method | Path | Auth | Request | Success | Errors |
|---|---|---|---|---|---|
| POST | `/api/auth/login` | none | `{"username","password"}` | `200 {"user": User}` + session cookie | `400` malformed, `401 {"error":"invalid username or password"}` (same message for unknown user and wrong password), `429` too many attempts (with `Retry-After` seconds), `503` busy |
| POST | `/api/auth/logout` | session (optional) | `{}` | `204`, cookie cleared, session deleted server-side | – |
| GET | `/api/auth/me` | session | – | `200 {"user": User}` | `401` |
| PUT | `/api/auth/password` | session | `{"currentPassword","newPassword"}` | `204` + **new** session cookie; every other session of the user is signed out | `400` validation, `401`, `403 {"error":"current password is incorrect"}`, `429` too many attempts (with `Retry-After`), `503` busy |
| DELETE | `/api/auth/sessions` | session | `{}` | `204` + **new** session cookie; every other session of the user is signed out | `401` |

Login rate limit: at most 10 failed logins per 15 minutes per **client IP** and, separately,
per **username** (case-insensitive); if either is exhausted the request gets `429` with
`Retry-After`. Attempts still in progress count against the limit, so concurrent bursts cannot
exceed it. A successful login clears only that username's counter, never the IP's. The client
IP is the TCP peer, or — if the peer is in `PIMED_TRUSTED_PROXIES` — the right-most
`X-Forwarded-For` address that is not itself a trusted proxy.

If a login request carries a session cookie, that old session is deleted server-side and
replaced by the new one.

`PUT /api/auth/password` validates `newPassword` first (`400`), then checks `currentPassword`.
It has its own limit of 10 wrong current passwords per 15 minutes per **account** (so failed
logins by others cannot block a signed-in user; a success clears it), and every wrong current
password also counts as a failed login of that **username**, so a stolen session cannot be used
to guess the password.

### Session revocation

Each user has a session epoch; a session is valid only while it carries its user's current
epoch. Changing or resetting a password, disabling the account and signing out everywhere bump
the epoch in the same atomic update, so they also revoke sessions that a login running at the
same moment is still creating. Revoked sessions are rejected with `401` and deleted. The two
self-service endpoints above revoke the caller's session too and answer with a fresh session
cookie, so a leaked copy of the old cookie stops working. A request that was already
authenticated when its user was disabled or revoked may still complete.

## Users (admin only)

| Method | Path | Auth | Request | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/users` | admin | – | `200 {"users": [User, ...]}` ordered by id | `401`, `403` |
| POST | `/api/users` | admin | `{"username","password","role"?}` (omitted `role` defaults to `"user"`; `"role": ""` or any value other than `"admin"`/`"user"` is `400`) | `201 {"user": User}` | `400`, `401`, `403`, `409` username taken, `503` busy |
| PATCH | `/api/users/{id}` | admin | `{"disabled": bool}` (required) | `200 {"user": User}`; disabling signs the user out everywhere | `400`, `401`, `403`, `404`, `409` own account / last active admin |
| DELETE | `/api/users/{id}` | admin | `{}` | `204`; the user's sessions are deleted too | `401`, `403`, `404`, `409` own account / last active admin |
| PUT | `/api/users/{id}/password` | admin | `{"password"}` | `204`; signs the user out everywhere | `400`, `401`, `403`, `404`, `409` own account, `503` busy |
| DELETE | `/api/users/{id}/sessions` | admin | `{}` | `204`; signs the user out everywhere (on your own account this session too, and the cookie is cleared) | `401`, `403`, `404` |

Rules:

- Admins cannot disable or delete their own account:
  `409 {"error":"you cannot disable or delete your own account"}`.
  (`{"disabled": false}` on yourself is a harmless no-op.)
- At least one active (not disabled) admin always remains: disabling or deleting the last one
  answers `409 {"error":"at least one active admin must remain"}`. The check is part of the same
  atomic database update, so two admins disabling each other at once cannot both succeed.
- Admins cannot reset their own password here (it would skip the current-password check):
  `409 {"error":"use your account page to change your own password"}` — use
  `PUT /api/auth/password`.
- `{id}` must be a positive integer in canonical form; anything else, or an unknown id, answers
  `404 {"error":"user not found"}`.
- Checks, in order: Content-Type (`415`), session (`401`), admin (`403`), body
  (`400`/`408`/`413`; a missing, `null` or non-boolean `disabled` answers
  `400 {"error":"\"disabled\" must be true or false"}`), malformed `{id}` (`404`), own account
  (`409`), unknown `{id}` (`404`), last active admin (`409`), password rules (`400`).

## Features (home-screen tabs)

A fixed catalogue of features, always listed in this order: `files`, `videos`, `music`,
`devices`, `console`.

```json
{ "key": "music", "available": false, "enabled": true }
```

- `available`: whether the feature is implemented in this build (not configurable; all
  `false` for now).
- `enabled`: admin toggle, `true` unless an admin turned the feature off.
- The SPA shows a tile as usable only when `available && enabled`.

| Method | Path | Auth | Request | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/features` | session | – | `200 {"features": [Feature, ...]}` in catalogue order | `401` |
| PATCH | `/api/features/{key}` | admin | `{"enabled": bool}` (required) | `200 {"feature": Feature}` | `400`, `401`, `403`, `404` unknown key |

`PATCH /api/features/{key}` checks, in order: Content-Type (`415`), session (`401`), admin
(`403`, so non-admins cannot probe which keys exist), body (`400`/`408`/`413`), key (`404`
`{"error":"unknown feature"}`). A missing, `null` or non-boolean `enabled` answers
`400 {"error":"\"enabled\" must be true or false"}`.

## Misc

| Method | Path | Auth | Success |
|---|---|---|---|
| GET | `/api/health` | none | `200 {"status":"ok"}` |

A known `/api/*` path with the wrong method → `405 {"error":"method not allowed"}` + `Allow`.
Any other `/api/*` path → `404 {"error":"not found"}`. Non-`/api` paths serve the SPA
(unknown paths fall back to `index.html`).

## Configuration (environment variables)

| Variable | Default | Meaning |
|---|---|---|
| `PIMED_ADDR` | `127.0.0.1:8080` | Listen address. Loopback by default: the backend is only meant to be reached through Caddy on the same host. In Docker (Caddy as a docker-compose sibling) the container sets `PIMED_ADDR=:8080`. |
| `PIMED_DATA_DIR` | `/data` | Files/media root (created if missing) |
| `PIMED_DB_PATH` | `/var/lib/pimed/pimed.db` | SQLite file (parent dir created if missing) |
| `PIMED_SETUP_CODE_FILE` | `<dir of PIMED_DB_PATH>/setup-code` | One-time first-run setup code (see "First-run setup"); deleted after setup. Under the systemd unit (`ProtectSystem=strict`) a path outside `/var/lib/pimed` must be added to `ReadWritePaths=` |
| `PIMED_COOKIE_SECURE` | `true` | Set `false` for plain-HTTP local development |
| `PIMED_SESSION_TTL` | `720h` | Session lifetime (Go duration) |
| `PIMED_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | Comma-separated CIDRs/IPs of reverse proxies whose `X-Forwarded-For` is trusted for the client IP. Set to an empty string to trust none. With docker-compose, set it to the compose network (e.g. `172.18.0.0/16`). |
| `PIMED_LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
