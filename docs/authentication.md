# Authentication

The dashboard supports three auth modes configured via the `AUTH_MODE` environment variable:

| Mode | Description |
|------|-------------|
| `none` | No authentication (default, backward compatible). **Every visitor gets full admin access** — only use on a trusted network. |
| `basic` | Local username/password authentication with bcrypt hashes |
| `oidc` | OpenID Connect provider (Google, Okta, Keycloak, Azure AD, etc.) |

## Roles

| Role | Permissions |
|------|------------|
| `viewer` | Read-only access — dashboard, lists, details, settings |
| `operator` | CRUD — create/delete backups, restores, schedules |
| `admin` | Full access including settings management |

## Sessions, WebSocket and headers

- **Session cookie.** After login (Basic or OIDC) the session JWT is set in a `velero_session` cookie that is `HttpOnly`, `SameSite=Lax` and `Path=/`. It is `Secure` when the request came over HTTPS or `FRONTEND_URL` is `https://` (override with `AUTH_COOKIE_SECURE=true|false`). Scripts on the page can't read it, so an XSS can't steal the session. Nothing is stored in `localStorage`.
- **CSRF.** Each session has a CSRF token derived from its ID. It is returned by `/api/auth/login` and `/api/auth/me`, and the frontend keeps it in memory. `POST`/`PATCH`/`DELETE` requests authenticated by the cookie must send it in `X-CSRF-Token`.
- **Cross-site requests.** In every auth mode, a state-changing request is refused when its `Origin` is not the request's own origin (scheme, host and port) or one listed in `SERVER_ALLOWED_ORIGINS`. It is also refused when it has no `Origin` and `Sec-Fetch-Site: cross-site`. Behind an Ingress or Gateway that keeps the `Host` header and sets `X-Forwarded-Proto`, nothing needs configuring. `X-Forwarded-Host` is honoured only from proxies listed in `SERVER_TRUSTED_PROXIES`. If the browser reaches the API through the Next.js frontend on a host other than the backend (for example docker-compose), either list the frontend URL in `SERVER_ALLOWED_ORIGINS` (the default includes `http://localhost:3000`) or add the frontend's address to `SERVER_TRUSTED_PROXIES`.
- **Logout and revocation.** `POST /api/auth/logout` revokes the current session server-side, so a copied cookie stops working immediately. If the revocation can't be saved, the logout returns `503` with `"code": "REVOCATION_PENDING"`. The revocation is then still enforced by that replica and retried in the background, and the UI signs out with a warning. Any other failure, including a `503` from a proxy or load balancer without that code, leaves the user signed in with an error, so they can try again.
- **Admin sign-out.** Admins can sign out every session of one user, for example after a lost laptop, a change to `AUTH_USERS` or an IdP group. In the UI this is under **Settings → Sessions**: pick **Username** or **Subject**, enter the value and click **Sign out user**. **Sign out everyone** asks for confirmation, and it signs you out too. The same is available as `POST /api/auth/sessions/revoke`:
  - `{"subject": "<iss>#<sub>"}` (OIDC) or `{"subject": "bob"}` (Basic) targets exactly one identity;
  - `{"username": "John Smith"}` matches a display name, which for OIDC can cover more than one person;
  - `{"all": true}` signs out everyone.

  Subjects appear in the `Session started` log line and in `/api/auth/me`. Sessions started after the sign-out keep working, so to keep someone out, also remove their access. If the sign-out can't be saved, the request returns `503` with `"code": "REVOCATION_PENDING"`. The server that answered already enforces it and keeps retrying the save, and the UI shows a warning that other replicas may lag until then.
- **Revocation storage.** The revocation list is kept in the same storage as clusters (SQLite, or the `velero-dashboard-sessions` ConfigMap) and survives restarts. Other replicas pick it up within 15 seconds. A stale read can never undo a revocation, because replicas merge what they read with what they know. Until a replica has read the list once, it can't tell revoked sessions apart, so it answers requests that need a session, logins included, with `503` and `"code": "SESSIONS_UNAVAILABLE"`, and keeps retrying the read (after 1s, doubling up to 15s). `/healthz` keeps answering meanwhile. Once the list has been read, a failed refresh keeps the last known list.
- **API clients.** Scripts get a Bearer token from `POST /api/auth/token` (Basic mode, same credentials, no cookie set) and send `Authorization: Bearer <token>`. They need no CSRF token. The browser login never returns the token. Don't send a session cookie together with a Bearer token: the cookie takes precedence and its CSRF rule then applies. Revocation applies to API tokens too.
- **Upgrading.** Sessions from versions before 1.4 have no session ID and are rejected, so users sign in again once after upgrading. Frontend and backend must be upgraded together.
- **OIDC.** `OIDC_REDIRECT_URL` must be on the same host as the dashboard (e.g. `https://velero.example.com/api/auth/oidc/callback`), so that the browser sends the session cookie to the dashboard. This was already required for the login flow cookie.
- **WebSocket.** The browser requests a single-purpose ticket from `/api/auth/ws-ticket` so the session token stays out of the WebSocket URL and access logs. Tickets last at most 30 seconds and cannot be used with the REST API. Each ticket carries the session ID, subject, start time and expiration. The server checks open sockets every 5 seconds and closes them when the session expires or is revoked. Revocations on another replica can take an additional 15 seconds to propagate. When the browser requests a new ticket, a `401` redirects it to login.
- **Rolling upgrades from v1.4.0.** Older tickets omit the session expiration. An upgraded server accepts a valid older ticket and closes the socket on the first check after the ticket expires. The browser reconnects automatically if the session is still valid.
- The frontend and the API send `X-Frame-Options: DENY`, `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy: no-referrer` and related headers. Internal error details (Kubernetes API messages, database errors) are logged server-side and are not returned to clients.

## Basic Auth Setup

```bash
# Generate a bcrypt hash for your password
htpasswd -nbBC 10 "" "your-password" | tr -d ':\n' | sed 's/$2y/$2a/'

# Set users as env var (user:hash:role, comma-separated)
AUTH_MODE=basic
AUTH_USERS="admin:$2a$10$...:admin,viewer:$2a$10$...:viewer"
JWT_SECRET="your-secret-key"
```

Hash every user with the same bcrypt cost (the `-C` value, 10 above). Logins for unknown usernames are checked against a hash at that cost, so they take as long as a wrong password for a real user and response times don't reveal which usernames exist. If the costs differ, the highest is used and the backend logs a warning at startup, because response times can then tell users apart.

## OIDC Setup

```bash
AUTH_MODE=oidc
JWT_SECRET="your-secret-key"
OIDC_ISSUER="https://accounts.google.com"
OIDC_CLIENT_ID="your-client-id"
OIDC_CLIENT_SECRET="your-client-secret"
OIDC_REDIRECT_URL="https://velero.example.com/api/auth/oidc/callback"
OIDC_ADMIN_GROUPS="velero-admins"
OIDC_OPERATOR_GROUPS="velero-operators"
OIDC_DEFAULT_ROLE="viewer"
```

The OIDC flow uses `state`, `nonce` and PKCE (S256). Set `FRONTEND_URL` to the public URL of the dashboard. After login, the backend sets the HttpOnly session cookie and redirects to `FRONTEND_URL/auth/callback`, which loads the user from `/api/auth/me`. No token is ever placed in the URL. Each OIDC user is identified by `<iss>#<sub>`, the only identity the OIDC spec guarantees to be stable and unique. Sign-out revocation uses it.

Groups from the OIDC token's `groups` claim are mapped to roles. Users matching `OIDC_ADMIN_GROUPS` get admin, `OIDC_OPERATOR_GROUPS` get operator, all others get the default role.
