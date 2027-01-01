# Deployment

## Helm Chart

The chart is published on every release in two places:

```bash
# OCI registry (GitHub Container Registry), no "helm repo add" needed
helm install velero-dashboard oci://ghcr.io/klinux/charts/velero-dashboard \
  --namespace velero

# Classic Helm repository (GitHub Pages)
helm repo add velero-dashboard https://klinux.github.io/velero-dashboard
helm repo update
helm install velero-dashboard velero-dashboard/velero-dashboard --namespace velero
```

Add `--version X.Y.Z` to pin a release. The chart pins the images to its `appVersion`.

### From a checkout

```bash
# Lint
make helm-lint

# Preview templates
make helm-template

# Install (dry-run first)
make helm-install

# Install for real
helm install velero-dashboard helm/velero-dashboard \
  --namespace velero \
  --set ingress.enabled=true \
  --set ingress.host=velero.example.com
```

## Helm Values

```yaml
# values.yaml overrides
backend:
  image:
    repository: ghcr.io/klinux/velero-dashboard-backend
    tag: ""  # defaults to the chart appVersion; avoid "latest"

frontend:
  image:
    repository: ghcr.io/klinux/velero-dashboard-frontend
    tag: ""  # defaults to the chart appVersion

velero:
  namespace: velero

ingress:
  enabled: true
  className: nginx
  host: velero.example.com
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt
  tls:
    - secretName: velero-dashboard-tls
      hosts:
        - velero.example.com
```

## Exposing the Dashboard

The dashboard needs `/api` and `/ws` routed to the backend and everything else to the frontend. The chart can create either an Ingress or a Gateway API `HTTPRoute`.

### Ingress

```yaml
ingress:
  enabled: true
  className: nginx
  host: velero.example.com
  tls:
    - hosts: [velero.example.com]
      secretName: velero-dashboard-tls
```

### Gateway API (HTTPRoute)

Requires the Gateway API CRDs (`gateway.networking.k8s.io/v1`) and an existing Gateway, for example from Envoy Gateway, Istio, Cilium, NGINX Gateway Fabric or GKE. TLS is terminated on the Gateway listener.

```yaml
httpRoute:
  enabled: true
  parentRefs:
    - name: shared-gateway
      namespace: gateway-system
      sectionName: https      # optional: a specific listener
  hostnames:
    - velero.example.com
  # Optional, for the /api and /ws rule (long-lived WebSockets, log downloads)
  timeouts:
    request: 0s
```

If the Gateway is in another namespace, its listener must allow routes from the release namespace (`allowedRoutes.namespaces`). Check that the route was accepted with:

```bash
kubectl get httproute -n velero velero-dashboard -o jsonpath='{.status.parents[*].conditions}'
```

Whichever you use, set `env.SERVER_TRUSTED_PROXIES` to the proxy's addresses, so that rate limiting sees the real client IP. The UI and API share one host, so requests are same-origin and `SERVER_ALLOWED_ORIGINS` does not need to change.

## RBAC

The Helm chart creates a dedicated `ServiceAccount` + `ClusterRole` with permissions for Velero CRDs and cluster storage:

```yaml
rules:
  # Velero CRDs
  - apiGroups: ["velero.io"]
    resources: [backups, restores, schedules, ...]
    verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
  # Core resources (read-only)
  - apiGroups: [""]
    resources: ["pods", "pods/log", "namespaces", "persistentvolumes", "persistentvolumeclaims"]
    verbs: ["get", "list", "watch"]
  # Multi-cluster storage (ConfigMap + Secrets)
  - apiGroups: [""]
    resources: ["configmaps"]
    verbs: ["get", "list", "watch", "create", "update", "patch"]
  - apiGroups: [""]
    resources: ["secrets"]
    verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
```

For tighter security, set `rbac.namespaced: true` in `values.yaml` to use a namespace-scoped `Role` instead of `ClusterRole`.

## Container Images

Images are published to the GitHub Container Registry for `linux/amd64` and `linux/arm64`:

```bash
docker pull ghcr.io/klinux/velero-dashboard-backend:X.Y.Z
docker pull ghcr.io/klinux/velero-dashboard-frontend:X.Y.Z
```

Tags: `X.Y.Z`, `X.Y`, `X`, `main`, `sha-<commit>` and `latest` (the main branch). Images up to 1.2.3 were also published on Docker Hub as `klinux/velero-dashboard-*`; newer releases are only on GHCR.

Building locally (pushes to `ghcr.io/klinux` by default; override with `REGISTRY=` and `DOCKER_USER=`):

```bash
# Build
make build                    # Both images
make build-backend            # Backend only
make build-frontend           # Frontend only

# Build with version tag
make build VERSION=1.0.0

# Push to registry
make push VERSION=1.0.0

# Build + push
make all VERSION=1.0.0
```

## Installing Velero via Helm

Velero provides an [official Helm chart](https://github.com/vmware-tanzu/helm-charts/tree/main/charts/velero) maintained by VMware Tanzu. This is the recommended approach for production and GitOps workflows (ArgoCD, Flux):

```bash
# Add the Velero Helm repository
helm repo add vmware-tanzu https://vmware-tanzu.github.io/helm-charts
helm repo update

# Install Velero (example with AWS/S3)
helm install velero vmware-tanzu/velero \
  --namespace velero --create-namespace \
  --set-file credentials.secretContents.cloud=/path/to/credentials \
  --set configuration.backupStorageLocation[0].provider=aws \
  --set configuration.backupStorageLocation[0].bucket=my-bucket \
  --set configuration.backupStorageLocation[0].config.region=us-east-1 \
  --set initContainers[0].name=velero-plugin-for-aws \
  --set initContainers[0].image=velero/velero-plugin-for-aws:v1.10.0 \
  --set initContainers[0].volumeMounts[0].mountPath=/target \
  --set initContainers[0].volumeMounts[0].name=plugins
```

**ArgoCD ApplicationSet** — Deploy Velero + Dashboard to all clusters:

```yaml
# Velero itself (official chart)
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: velero
spec:
  source:
    repoURL: https://vmware-tanzu.github.io/helm-charts
    chart: velero
    targetRevision: "11.3.2"
    helm:
      values: |
        configuration:
          backupStorageLocation:
            - provider: aws
              bucket: my-bucket
              config:
                region: us-east-1
  destination:
    namespace: velero

---
# Velero Dashboard
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: velero-dashboard
spec:
  source:
    repoURL: https://your-registry/charts
    chart: velero-dashboard
    targetRevision: "1.0.0"
  destination:
    namespace: velero
```

## Local Testing with Kind + Velero

If you don't have a cluster with Velero, you can set one up locally:

```bash
# Create local cluster
kind create cluster --name velero-test

# Install MinIO (S3-compatible storage)
kubectl apply -f https://raw.githubusercontent.com/vmware-tanzu/velero/main/examples/minio/00-minio-deployment.yaml

# Create credentials file
cat > /tmp/minio-credentials <<EOF
[default]
aws_access_key_id = minio
aws_secret_access_key = minio123
EOF

# Install Velero
velero install \
  --provider aws \
  --bucket velero \
  --secret-file /tmp/minio-credentials \
  --plugins velero/velero-plugin-for-aws:v1.10.0 \
  --backup-location-config region=minio,s3ForcePathStyle=true,s3Url=http://minio.velero.svc:9000 \
  --use-volume-snapshots=false

# Verify
kubectl get pods -n velero
kubectl get bsl -n velero

# Now start the dashboard
./dev.sh all
```
