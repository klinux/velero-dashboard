# API Reference

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | `/healthz` | Public | Health check |
| GET | `/api/auth/config` | Public | Auth mode configuration |
| POST | `/api/auth/login` | Public | Basic auth login for the browser: sets the HttpOnly session cookie, returns `csrfToken` (never the token) |
| POST | `/api/auth/token` | Public | Basic auth: returns a Bearer `token` and `expiresAt` for scripts; sets no cookie |
| GET | `/api/auth/oidc/login` | Public | OIDC login redirect |
| GET | `/api/auth/oidc/callback` | Public | OIDC callback |
| GET | `/api/auth/me` | Viewer+ | Current user, plus `csrfToken` for cookie sessions |
| POST | `/api/auth/logout` | Viewer+ | Revoke the current session and clear the cookie |
| POST | `/api/auth/sessions/revoke` | Admin | Sign out one identity (`{"subject": "..."}`), a display name (`{"username": "..."}`) or everyone (`{"all": true}`). `204`, or `503` with `code: REVOCATION_PENDING` if it is enforced but not saved yet |
| GET | `/api/auth/ws-ticket` | Viewer+ | Short-lived (30s) ticket for opening `/ws` |
| GET | `/api/clusters` | Viewer+ | List all clusters |
| GET | `/api/clusters/:id` | Viewer+ | Get cluster details |
| POST | `/api/clusters` | Admin | Add a new cluster |
| PATCH | `/api/clusters/:id` | Admin | Update cluster configuration |
| DELETE | `/api/clusters/:id` | Admin | Remove a cluster |
| GET | `/api/dashboard/stats` | Viewer+ | Aggregated statistics |
| GET | `/api/backups?cluster=<id>` | Viewer+ | List backups (optional cluster filter) |
| GET | `/api/backups/:name?cluster=<id>` | Viewer+ | Get backup details |
| POST | `/api/backups?cluster=<id>` | Operator+ | Create a backup |
| DELETE | `/api/backups/:name?cluster=<id>` | Operator+ | Delete a backup |
| GET | `/api/restores?cluster=<id>` | Viewer+ | List restores |
| GET | `/api/restores/:name?cluster=<id>` | Viewer+ | Get restore details |
| POST | `/api/restores?cluster=<id>` | Operator+ | Create a restore |
| POST | `/api/restores/cross-cluster` | Operator+ | Create cross-cluster restore |
| GET | `/api/backups/shared` | Viewer+ | List backups available across clusters via shared BSLs |
| GET | `/api/schedules?cluster=<id>` | Viewer+ | List schedules |
| GET | `/api/schedules/:name?cluster=<id>` | Viewer+ | Get schedule details |
| POST | `/api/schedules?cluster=<id>` | Operator+ | Create a schedule |
| PATCH | `/api/schedules/:name?cluster=<id>` | Operator+ | Toggle pause/resume |
| DELETE | `/api/schedules/:name?cluster=<id>` | Operator+ | Delete a schedule |
| GET | `/api/settings/backup-locations?cluster=<id>` | Viewer+ | List BSLs |
| GET | `/api/settings/snapshot-locations?cluster=<id>` | Viewer+ | List VSLs |
| GET | `/api/settings/server-info` | Viewer+ | Dashboard version and config |
| GET | `/api/notifications/webhooks` | Admin | List webhook configurations |
| POST | `/api/notifications/webhooks` | Admin | Create a webhook |
| PATCH | `/api/notifications/webhooks/:id` | Admin | Update a webhook |
| DELETE | `/api/notifications/webhooks/:id` | Admin | Delete a webhook |
| POST | `/api/notifications/webhooks/:id/test` | Admin | Send test notification |
| WS | `/ws?ticket=<ticket>` | Ticket | Real-time events (tagged with cluster ID). The ticket comes from `/api/auth/ws-ticket`; the session token is not accepted in the URL, so it never ends up in proxy or access logs |

**Note:** All Velero resource endpoints accept an optional `?cluster=<id>` query parameter. If omitted, the default cluster is used (for backward compatibility).

**Authentication:** browsers use the `velero_session` cookie and send `X-CSRF-Token` on `POST`/`PATCH`/`DELETE`; scripts get a token from `/api/auth/token` and send `Authorization: Bearer <token>` instead (no CSRF token needed). See [Authentication](authentication.md#sessions-websocket-and-headers).

When `POST /api/auth/sessions/revoke` affects the administrator's own cookie session, the server clears the cookie and returns `X-Session-Revoked: true` on both `204` and `503 REVOCATION_PENDING`. The browser can return to sign-in immediately, even if another replica has not yet received the revocation.

Error responses include an `error` message and may include a `code` to guide the client.

- `503 SESSIONS_UNAVAILABLE` means the backend is still loading the revocation list. Retry after the interval in `Retry-After`.
- `503 REVOCATION_PENDING` from logout or admin revocation means the responding replica enforces the revocation and will retry saving it. A generic `503` does not confirm revocation.
