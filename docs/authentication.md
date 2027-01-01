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

- The browser keeps the session JWT and sends it as a `Bearer` header. WebSocket connections use a separate single-purpose ticket (30s lifetime, fetched from `/api/auth/ws-ticket`) in the URL, so the session token is never written to proxy or access logs. A ticket is not accepted by the REST API.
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

The OIDC flow uses `state`, `nonce` and PKCE (S256). Set `FRONTEND_URL` to the public URL of the dashboard: after login the backend redirects to `FRONTEND_URL/auth/callback` with the session token in the URL fragment, which is never sent to servers or written to proxy logs.

Groups from the OIDC token's `groups` claim are mapped to roles. Users matching `OIDC_ADMIN_GROUPS` get admin, `OIDC_OPERATOR_GROUPS` get operator, all others get the default role.
