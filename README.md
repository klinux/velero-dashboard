<div align="center">
  <img src="frontend/public/favicon.svg" alt="Velero Dashboard logo" width="110" height="110">

  <h1>Velero Dashboard</h1>

  <p>A web UI for managing <a href="https://velero.io/">Velero</a> backups, restores and schedules across Kubernetes clusters.</p>

  <p>
    <a href="https://github.com/klinux/velero-dashboard/releases/latest"><img src="https://img.shields.io/github/v/release/klinux/velero-dashboard?sort=semver&label=release" alt="Latest release"></a>
    <a href="https://github.com/klinux/velero-dashboard/actions/workflows/docker-build.yml"><img src="https://img.shields.io/github/actions/workflow/status/klinux/velero-dashboard/docker-build.yml?branch=main&label=build" alt="Build status"></a>
    <a href="https://github.com/klinux/velero-dashboard/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/klinux/velero-dashboard/test.yml?branch=main&label=tests" alt="Test status"></a>
    <a href="https://github.com/klinux/velero-dashboard/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/klinux/velero-dashboard/release.yml?label=release%20pipeline" alt="Release pipeline status"></a>
  </p>
  <p>
    <a href="https://github.com/klinux/velero-dashboard/pkgs/container/charts%2Fvelero-dashboard"><img src="https://img.shields.io/badge/helm-oci%3A%2F%2Fghcr.io-0f1689?logo=helm" alt="Helm chart on GHCR"></a>
    <a href="https://github.com/klinux/velero-dashboard/pkgs/container/velero-dashboard-backend"><img src="https://img.shields.io/badge/images-ghcr.io-2088ff?logo=github" alt="Container images on GHCR"></a>
    <img src="https://img.shields.io/github/go-mod/go-version/klinux/velero-dashboard?filename=backend%2Fgo.mod&logo=go" alt="Go version">
    <a href="LICENSE"><img src="https://img.shields.io/github/license/klinux/velero-dashboard" alt="License"></a>
  </p>

  <p>
    <a href="https://klinux.github.io/velero-dashboard/"><b>Website</b></a> ·
    <a href="#quick-start"><b>Quick start</b></a> ·
    <a href="docs/"><b>Documentation</b></a> ·
    <a href="https://github.com/klinux/velero-dashboard/releases"><b>Releases</b></a>
  </p>
</div>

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
helm install velero-dashboard oci://ghcr.io/klinux/charts/velero-dashboard \
  --namespace velero \
  --set ingress.enabled=true \
  --set ingress.host=velero.example.com
```

To use the Gateway API instead of Ingress, set `httpRoute.enabled=true` and `httpRoute.parentRefs` (see [Exposing the dashboard](docs/deployment.md#exposing-the-dashboard)). The chart is also available from the classic Helm repository at `https://klinux.github.io/velero-dashboard`, and the images are on `ghcr.io/klinux/velero-dashboard-{backend,frontend}` (see [Deployment](docs/deployment.md)).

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
