# Configuration

The backend is configured with environment variables. With Helm, most of them are set from `values.yaml` (see [Deployment](deployment.md)).

| Variable | Default | Description |
|----------|---------|-------------|
| `KUBECONFIG` | `~/.kube/config` | Path to kubeconfig file (legacy single-cluster mode) |
| `VELERO_NAMESPACE` | `velero` | Namespace where Velero is installed (legacy mode) |
| `CLUSTER_STORAGE_TYPE` | `auto` | Cluster and webhook storage: `kubernetes` (ConfigMap + Secrets), `sqlite`, or `auto` (Kubernetes when running in a cluster, SQLite otherwise) |
| `CLUSTER_DB_PATH` | `./clusters.db` (`/data/clusters.db` in the image) | SQLite database for cluster configurations and webhooks. In Docker, mount a volume at `/data` to persist it |
| `CLUSTER_ENCRYPTION_KEY` | (auto-generated) | AES-256 encryption key for credentials (and, with SQLite storage, webhook URLs), at least 32 characters (`openssl rand -base64 32`). Shorter keys are rejected. |
| `SERVER_PORT` | `8080` | Backend API port |
| `SERVER_ALLOWED_ORIGINS` | `http://localhost:3000` | CORS allowed origins; also accepted as WebSocket origins (same-origin is always accepted) |
| `SERVER_TRUSTED_PROXIES` | | Comma-separated IPs/CIDRs of your ingress/proxy. When set, the client IP for rate limiting comes from `X-Forwarded-For`, trusted only from these proxies |
| `FRONTEND_URL` | `http://localhost:3001` | Public URL of the frontend, used for the OIDC redirect after login |
| `NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS` | `false` | Allow webhooks to private addresses (10.x, 192.168.x, …). Loopback and cloud metadata addresses are always blocked |
| `BACKEND_URL` | `http://localhost:8080` | Backend URL (used by frontend proxy) |
| `AUTH_MODE` | `none` | Auth mode: `none`, `basic`, `oidc` |
| `JWT_SECRET` | (auto-generated) | Secret for JWT signing (HS256) |
| `JWT_EXPIRATION` | `24h` | Session lifetime (cookie and token expiry) |
| `AUTH_COOKIE_SECURE` | `auto` | `Secure` flag on the session cookie: `auto` (when the request is HTTPS or `FRONTEND_URL` is `https://`), `true` or `false` |
| `AUTH_USERS` | | Basic mode users: `user:bcrypt_hash:role,...` |
| `OIDC_ISSUER` | | OIDC provider issuer URL |
| `OIDC_CLIENT_ID` | | OIDC client ID |
| `OIDC_CLIENT_SECRET` | | OIDC client secret |
| `OIDC_REDIRECT_URL` | | OIDC callback URL |
| `OIDC_ROLE_CLAIM` | `groups` | OIDC claim for role mapping |
| `OIDC_ADMIN_GROUPS` | `velero-admins` | Groups mapped to admin role |
| `OIDC_OPERATOR_GROUPS` | `velero-operators` | Groups mapped to operator role |
| `OIDC_DEFAULT_ROLE` | `viewer` | Default role for authenticated users |

**Legacy Mode:** When `KUBECONFIG` is set and no clusters exist in the database, the dashboard automatically creates a default cluster using the legacy configuration. This ensures backward compatibility with existing deployments.
