# Architecture

```
┌─────────────┐     ┌──────────────────┐     ┌──────────────────┐
│   Browser   │───▶│ Next.js Frontend │───▶│  Go Backend API  │
│  (Mantine)  │     │ :3000 / :3001    │     │  :8080           │
│             │◀───│                  │◀───│                  │
│  WebSocket  │     │ React Query      │     │  Fiber + WS      │
└─────────────┘     └──────────────────┘     └────────┬─────────┘
                                                      │
                                              K8s Dynamic Client
                                                      │
                                             ┌────────▼─────────┐
                                             │ Kubernetes API   │
                                             │ Velero CRDs      │
                                             │ (velero.io/v1)   │
                                             └──────────────────┘
```

**Key design decisions:**
- **No CLI wrapping** — The backend uses `client-go` dynamic client to interact with Velero CRDs directly, avoiding the security risks and fragility of shelling out to the Velero CLI
- **No database** — All data comes from the Kubernetes API in real-time
- **WebSocket informers** — The backend watches Velero resources and broadcasts changes to connected clients

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Backend | Go 1.25, Fiber, client-go, zap |
| Frontend | Next.js 15, Mantine v7, React Query, mantine-datatable |
| Real-time | WebSocket (Fiber + native browser API) |
| Deployment | Helm chart, Docker (distroless), RBAC |
| Tests | Go testing + Vitest |

## Project Structure

```
velero/
├── dev.sh                      # Development script (like FuseOne)
├── Makefile                    # Build, push, test, helm targets
├── docker-compose.yml          # Dev environment
├── LICENSE                     # MIT
├── CONTRIBUTING.md             # PR guidelines and code of conduct
│
├── examples/                   # Cluster setup examples
│   ├── README.md               # Detailed setup guides
│   ├── gke-setup.sh            # GKE service account automation
│   └── eks-setup.sh            # EKS service account automation
│
├── backend/
│   ├── cmd/server/main.go      # Entry point, routes, lifecycle
│   ├── internal/
│   │   ├── config/config.go    # Env-based configuration
│   │   ├── auth/               # Authentication package
│   │   │   ├── auth.go         # Interface, roles, hierarchy
│   │   │   ├── jwt.go          # JWT generation/validation
│   │   │   ├── middleware.go   # Auth + role middleware
│   │   │   ├── none.go         # No-auth provider (default)
│   │   │   ├── basic.go        # Username/password provider
│   │   │   ├── oidc.go         # OIDC provider
│   │   │   └── auth_test.go    # 8 test functions
│   │   ├── cluster/            # Multi-cluster management
│   │   │   ├── types.go        # Cluster models
│   │   │   ├── store.go        # Storage interface + factory
│   │   │   ├── store_sqlite.go # SQLite implementation (dev)
│   │   │   ├── store_kubernetes.go # K8s ConfigMap+Secret (production)
│   │   │   ├── manager.go      # ClusterManager (orchestration + reconciliation)
│   │   │   └── kubeconfig.go   # Token-to-kubeconfig converter
│   │   ├── k8s/
│   │   │   ├── client.go       # K8s client (kubeconfig + token auth)
│   │   │   ├── velero.go       # Velero CRD CRUD operations
│   │   │   ├── informers.go    # Watch loop → WebSocket broadcast + notification dispatch
│   │   │   ├── types.go        # Request/Response DTOs
│   │   │   └── velero_test.go  # 15 unit tests
│   │   ├── notification/       # Webhook notification system
│   │   │   ├── types.go        # Webhook config, event types
│   │   │   ├── store.go        # Storage interface + factory
│   │   │   ├── store_sqlite.go # SQLite implementation (dev)
│   │   │   ├── store_kubernetes.go # K8s ConfigMap+Secret (production)
│   │   │   ├── notifier.go     # Notification manager (dispatch + metrics)
│   │   │   ├── adapter.go      # EventNotifier interface bridge
│   │   │   ├── slack.go        # Slack webhook sender
│   │   │   ├── teams.go        # Microsoft Teams webhook sender
│   │   │   ├── discord.go      # Discord webhook sender
│   │   │   └── webhook.go      # Generic webhook sender
│   │   ├── handler/            # HTTP handlers
│   │   │   ├── cluster.go      # Cluster CRUD endpoints (admin-only)
│   │   │   ├── notification.go # Webhook CRUD + test endpoints
│   │   │   └── cross_cluster.go # Shared backups + cross-cluster restore
│   │   ├── middleware/cors.go
│   │   ├── metrics/metrics.go  # Prometheus metrics (Velero + webhook delivery)
│   │   └── ws/hub.go           # WebSocket connection manager
│   ├── Dockerfile
│   └── Makefile
│
├── frontend/
│   ├── src/
│   │   ├── app/                # Next.js App Router pages
│   │   │   ├── page.tsx        # Dashboard
│   │   │   ├── login/          # Login page (basic + OIDC)
│   │   │   ├── auth/callback/  # OIDC callback handler
│   │   │   ├── clusters/       # Cluster management (admin)
│   │   │   ├── backups/        # Backup list, detail, create
│   │   │   ├── restores/       # Restore list, create
│   │   │   ├── schedules/      # Schedule list, create
│   │   │   └── settings/       # BSL + VSL configuration
│   │   ├── components/         # Reusable UI components
│   │   │   ├── cluster-selector.tsx       # Header cluster dropdown
│   │   │   ├── create-cluster-modal.tsx   # Add cluster modal
│   │   │   ├── edit-cluster-modal.tsx     # Edit cluster modal
│   │   │   └── webhook-config-modal.tsx   # Webhook create/edit modal
│   │   ├── hooks/              # React Query + WebSocket hooks
│   │   │   ├── use-clusters.ts # Cluster management hooks
│   │   │   ├── use-restores.ts # Restore + cross-cluster restore hooks
│   │   │   └── use-webhooks.ts # Webhook CRUD hooks
│   │   ├── lib/                # API client, auth store, types, utilities
│   │   │   └── cluster.ts      # Zustand cluster state
│   │   └── __tests__/          # 58 Vitest tests
│   ├── Dockerfile
│   └── vitest.config.ts
│
└── helm/velero-dashboard/      # Helm chart
    ├── Chart.yaml
    ├── values.yaml
    └── templates/              # K8s manifests + RBAC
```
