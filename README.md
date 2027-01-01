# Velero Dashboard

<div align="center">
  <img src="frontend/public/favicon.svg" alt="Velero Dashboard Logo" width="120" height="120">
</div>

<br>

A modern web dashboard for managing [Velero](https://velero.io/) backups in Kubernetes clusters.

## Screenshots

<div align="center">

### Dashboard Overview
![Dashboard](images/dashboard.png)

### Backup Management
<table>
  <tr>
    <td><img src="images/list_backup.png" alt="Backup List" width="400"/></td>
    <td><img src="images/add_backup.png" alt="Add Backup" width="400"/></td>
  </tr>
  <tr>
    <td><img src="images/compare_backups.png" alt="Compare Backups" width="400"/></td>
    <td><img src="images/backup_log.png" alt="Backup Logs" width="400"/></td>
  </tr>
</table>

### Schedule Management
<table>
  <tr>
    <td><img src="images/list_scheduler.png" alt="Schedule List" width="400"/></td>
    <td><img src="images/add_scheduler.png" alt="Add Schedule" width="400"/></td>
  </tr>
</table>

### Multi-Cluster Management
![Clusters](images/clusters.png)

### Settings & Webhook Notifications
<table>
  <tr>
    <td><img src="images/settings.png" alt="Settings" width="400"/></td>
    <td><img src="images/notifications.png" alt="Webhook Notifications" width="400"/></td>
  </tr>
  <tr>
    <td><img src="images/add_bsl.png" alt="Add BSL" width="400"/></td>
    <td><img src="images/add_vsl.png" alt="Add VSL" width="400"/></td>
  </tr>
</table>

</div>

---

Built with **Go** + **Next.js** + **Mantine**, interacting directly with Velero CRDs via the Kubernetes API (no CLI wrapping).

## Features

- **Multi-cluster support** — Manage Velero backups across multiple Kubernetes clusters from a single dashboard
- **Cross-cluster restore** — Detect shared Backup Storage Locations across clusters and restore backups from one cluster to another
- **Dashboard** — Overview with backup stats, success rate, and recent activity
- **Backups** — List, create, view details, and delete backups
- **Restores** — Create restores from completed backups, track progress, with best practices guidance
- **Restore best practices** — Pre-restore checklist, PV/PVC warnings, namespace mapping guidance, post-restore validation guide
- **Schedules** — Create cron-based backup schedules, pause/resume, delete
- **Settings** — View Backup Storage Locations, Volume Snapshot Locations, and Webhook Notifications
- **Webhook notifications** — Alerts to Slack, Microsoft Teams, Discord, or generic webhooks on backup failures, restore failures, and BSL unavailability
- **Real-time** — WebSocket updates on backup/restore status changes
- **Dark mode** — Automatic or manual light/dark theme toggle
- **Notifications** — Toast notifications on backup completion/failure
- **Authentication** — Built-in Basic auth and OIDC (Google, Okta, Keycloak, Azure AD)
- **Token-based auth** — Service account token authentication for managed clusters (GKE, EKS, AKS)
- **Role-based access** — Viewer, Operator, Admin roles with UI and API enforcement
- **Pagination & search** — Client-side filtering and paging on all data tables

## Quick Start

Install with Helm into the namespace where Velero runs:

```bash
helm repo add velero-dashboard https://klinux.github.io/velero-dashboard
helm repo update

helm install velero-dashboard velero-dashboard/velero-dashboard \
  --namespace velero \
  --set ingress.enabled=true \
  --set ingress.host=velero.example.com
```

By default there is no authentication (`AUTH_MODE=none`) and every visitor is an admin. Set up [Basic auth or OIDC](docs/authentication.md) before exposing the dashboard.

For local development (`./dev.sh all`) see [Development](docs/development.md).

## Documentation

| Topic | What is there |
|-------|---------------|
| [Authentication](docs/authentication.md) | Auth modes, roles, Basic auth and OIDC setup, sessions and WebSocket tickets |
| [Multi-cluster](docs/multi-cluster.md) | Connecting clusters (kubeconfig or token), storage backends, cross-cluster restore |
| [Webhook notifications](docs/notifications.md) | Slack, Teams, Discord and generic webhooks |
| [Configuration](docs/configuration.md) | All environment variables |
| [Deployment](docs/deployment.md) | Helm chart and values, RBAC, Docker images, installing Velero, local Kind setup |
| [API reference](docs/api.md) | REST and WebSocket endpoints |
| [Architecture](docs/architecture.md) | How it works, tech stack, project structure |
| [Development](docs/development.md) | Running locally and testing |
| [Cluster setup scripts](examples/README.md) | Service account setup for GKE and EKS |

## Roadmap

- [x] Authentication (Basic + OIDC with role-based access)
- [x] Backup log viewer (via DownloadRequest CRD)
- [x] Backup/restore progress bar (real-time via WebSocket)
- [x] Spotlight search (Cmd+K) for quick navigation
- [x] Backup size metrics and storage usage charts
- [x] Backup comparison (diff between two backups)
- [x] Multi-cluster support (kubeconfig + token authentication)
- [x] Kubernetes ConfigMap/Secret storage for cluster configurations
- [x] Cross-cluster aggregated dashboard stats
- [x] Real-time notifications for backup/restore failures (all clusters)
- [x] GitOps/declarative cluster provisioning with reconciliation loop
- [x] Prometheus metrics endpoint (`/metrics`)
- [x] API rate limiting
- [x] Webhook notifications (Slack, Teams, Discord, generic)
- [x] Cross-cluster restore via shared BSLs
- [x] Restore best practices panel and post-restore validation guide

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines, code of conduct, and PR requirements.

## License

[MIT](LICENSE) - Kleber Rocha
