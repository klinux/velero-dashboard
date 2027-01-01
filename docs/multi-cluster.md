# Multi-Cluster Support

The dashboard supports managing Velero backups across multiple Kubernetes clusters from a single installation. This is ideal for:
- **Multi-environment setups** (dev, staging, production)
- **Multi-region deployments** (US, EU, APAC)
- **Multi-tenant architectures** (per-team or per-customer clusters)

## Authentication Methods

The dashboard supports two ways to connect to clusters:

### 1. Kubeconfig File (Traditional)
Upload or paste a standard kubeconfig file. Works best for:
- Local development clusters (minikube, kind, k3s)
- Direct cluster access with embedded certificates
- Clusters using certificate-based authentication

### 2. Service Account Token (Recommended for Managed Clusters)
Authenticate using API server URL + bearer token + CA certificate. Ideal for:
- **Managed Kubernetes services** (GKE, EKS, AKS)
- Clusters with exec-based authentication plugins (kubeconfigs added through the UI/API may not use `exec` or `auth-provider` plugins, nor reference local files such as `tokenFile` or certificate paths — use embedded `*-data` fields)
- Long-lived credentials without CLI tool dependencies
- Fine-grained RBAC control

## Quick Setup

**For GKE, EKS, or other managed clusters**, use the automated setup scripts:

```bash
# Google Kubernetes Engine (GKE)
./examples/gke-setup.sh

# Amazon Elastic Kubernetes Service (EKS)
./examples/eks-setup.sh

# Manual setup for any cluster
# See: examples/README.md
```

These scripts:
1. Create a service account with appropriate Velero permissions
2. Generate a long-lived access token
3. Output the API server URL, token, and CA certificate
4. Provide step-by-step instructions for adding the cluster to the dashboard

**Full documentation:** See [`examples/README.md`](../examples/README.md) for detailed setup instructions, troubleshooting, and security best practices.

## Storage Backends

| Backend | Use Case | How It Works |
|---------|----------|--------------|
| **SQLite** (default) | Local development, single-node | Encrypted DB file (`clusters.db`) |
| **Kubernetes** | Production in-cluster | ConfigMap for metadata + Secrets for kubeconfigs |
| **Auto** (recommended) | Any | Auto-detects: K8s when in-cluster, SQLite otherwise |

Credentials are encrypted at rest using AES-256-GCM. Set via `CLUSTER_ENCRYPTION_KEY` or auto-generated.

## Adding Clusters

### Via Dashboard UI
1. Navigate to **Settings → Clusters** (admin-only)
2. Click **"Add Cluster"**
3. Choose authentication method:
   - **Kubeconfig File**: Upload/paste kubeconfig
   - **Service Account Token**: Enter API server, token, and CA cert
4. Set the Velero namespace (usually `velero`)
5. Optionally mark as default cluster
6. Switch between clusters using the dropdown in the header

### Via Helm (Declarative/GitOps)
Pre-configure clusters in `values.yaml` for GitOps workflows:

```yaml
cluster:
  clusters:
    - name: production
      namespace: velero
      isDefault: true
      secretName: velero-dashboard-cluster-production
    - name: staging
      namespace: velero
      secretName: velero-dashboard-cluster-staging
```

Then create the corresponding Secrets with kubeconfig data:

```bash
kubectl create secret generic velero-dashboard-cluster-production \
  -n velero \
  --from-file=kubeconfig=/path/to/prod-kubeconfig
```

### Via kubectl (External/GitOps)
Create Secrets with labels and annotations — the dashboard auto-discovers them:

```bash
kubectl create secret generic velero-dashboard-cluster-prod \
  -n velero \
  --from-file=kubeconfig=/path/to/kubeconfig \
  -l app.kubernetes.io/name=velero-dashboard \
  -l app.kubernetes.io/component=cluster-kubeconfig

kubectl annotate secret velero-dashboard-cluster-prod -n velero \
  velero-dashboard/cluster-name=production \
  velero-dashboard/cluster-namespace=velero \
  velero-dashboard/is-default=true
```

The reconciliation loop detects new/deleted Secrets within ~30 seconds and automatically connects or disconnects clusters.

## Cross-Cluster Dashboard

When multiple clusters are connected, the dashboard shows an **"All Clusters Overview"** bar with aggregated stats (total backups, success rate, failures) across all clusters. Notifications for backup/restore failures are shown for **all clusters**, even when viewing a different cluster.

All Velero operations (backups, restores, schedules) are scoped to the selected cluster. The dashboard maintains separate WebSocket connections for real-time updates from each cluster.

## Cross-Cluster Restore

When multiple clusters share the same Backup Storage Location (same provider, bucket, and prefix), backups from one cluster can be restored onto another. This is a native Velero capability — the dashboard detects shared BSLs automatically and provides a guided 4-step workflow:

1. **Select source cluster** — The cluster that owns the backup
2. **Select backup** — Only completed backups from shared BSLs are shown
3. **Select target cluster** — The cluster to restore into (must share the BSL)
4. **Configure** — Namespace mapping, resource filtering, existing resource policy
