#!/bin/bash
#
# EKS Service Account Setup for Velero Dashboard
#
# This script creates a service account in your EKS cluster with the necessary
# permissions to manage Velero backups, restores, and schedules.
#
# Prerequisites:
#   - AWS CLI configured with appropriate credentials
#   - kubectl configured to connect to your EKS cluster
#   - Velero installed in the cluster
#
# Usage:
#   ./eks-setup.sh [options]
#
# Options:
#   -n, --namespace NAMESPACE    Velero namespace (default: velero)
#   -s, --sa-name NAME          Service account name (default: velero-dashboard)
#   -d, --duration DURATION     Issue a time-bound token instead of a Secret-bound one (e.g. 720h)
#   -h, --help                  Show this help message
#

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Default values
NAMESPACE="velero"
SA_NAME="velero-dashboard"
TOKEN_DURATION=""  # empty: Secret-bound token

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        -n|--namespace)
            NAMESPACE="$2"
            shift 2
            ;;
        -s|--sa-name)
            SA_NAME="$2"
            shift 2
            ;;
        -d|--duration)
            TOKEN_DURATION="$2"
            shift 2
            ;;
        -h|--help)
            head -n 20 "$0" | tail -n +2 | sed 's/^# //'
            exit 0
            ;;
        *)
            echo -e "${RED}Unknown option: $1${NC}"
            exit 1
            ;;
    esac
done

echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${BLUE}  EKS Service Account Setup for Velero Dashboard${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo ""

# Check prerequisites
if ! command -v kubectl &> /dev/null; then
    echo -e "${RED}❌ kubectl is not installed${NC}"
    exit 1
fi

if ! command -v aws &> /dev/null; then
    echo -e "${RED}❌ AWS CLI is not installed${NC}"
    exit 1
fi

if ! kubectl cluster-info &> /dev/null; then
    echo -e "${RED}❌ Not connected to a Kubernetes cluster${NC}"
    exit 1
fi

CLUSTER_NAME=$(kubectl config current-context | cut -d'/' -f2)
API_SERVER=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')

echo -e "${GREEN}✓${NC} Connected to cluster: ${YELLOW}${CLUSTER_NAME}${NC}"
echo -e "${GREEN}✓${NC} API Server: ${YELLOW}${API_SERVER}${NC}"
echo ""

# Create namespace
echo -e "${BLUE}[1/5]${NC} Checking namespace..."
kubectl create namespace "$NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
echo -e "${GREEN}✓${NC} Namespace ready"
echo ""

# Create service account
echo -e "${BLUE}[2/5]${NC} Creating service account..."
kubectl create serviceaccount "$SA_NAME" -n "$NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
echo -e "${GREEN}✓${NC} Service account created"
echo ""

# Create Role
echo -e "${BLUE}[3/5]${NC} Creating Role..."
cat <<EOF | kubectl apply -f -
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: velero-dashboard
  namespace: ${NAMESPACE}
rules:
# The dashboard only reads and manages Velero resources in the Velero
# namespace, so a namespaced Role is enough: a leaked token cannot read
# pods, logs or anything else in the cluster.
- apiGroups: ["velero.io"]
  resources:
  - backups
  - restores
  - schedules
  - backupstoragelocations
  - volumesnapshotlocations
  - deletebackuprequests
  - downloadrequests
  - serverstatusrequests
  - podvolumebackups
  - podvolumerestores
  verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
EOF
echo -e "${GREEN}✓${NC} Role created"
echo ""

# Create RoleBinding
echo -e "${BLUE}[4/5]${NC} Creating RoleBinding..."
cat <<EOF | kubectl apply -f -
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: velero-dashboard
  namespace: ${NAMESPACE}
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: velero-dashboard
subjects:
- kind: ServiceAccount
  name: ${SA_NAME}
  namespace: ${NAMESPACE}
EOF
echo -e "${GREEN}✓${NC} RoleBinding created"
echo ""

# Create token secret
echo -e "${BLUE}[5/5]${NC} Creating token secret..."
SECRET_NAME="${SA_NAME}-token"
if [ -n "$TOKEN_DURATION" ]; then
    # Time-bound token from the TokenRequest API. The API server may cap the
    # lifetime below the requested duration; re-run this script to rotate.
    TOKEN=$(kubectl create token "$SA_NAME" -n "$NAMESPACE" --duration "$TOKEN_DURATION")
    CA_CERT=$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')
    echo -e "${GREEN}✓${NC} Created token (requested lifetime: ${TOKEN_DURATION})"
else
    # Long-lived token bound to a Secret. It does not expire on its own:
    # revoke or rotate it by deleting the Secret and running this script again.
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: Secret
metadata:
  name: ${SECRET_NAME}
  namespace: ${NAMESPACE}
  annotations:
    kubernetes.io/service-account.name: ${SA_NAME}
type: kubernetes.io/service-account-token
EOF
    # Wait for the token controller to populate the Secret
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        TOKEN=$(kubectl get secret "$SECRET_NAME" -n "$NAMESPACE" -o jsonpath='{.data.token}' | base64 -d)
        [ -n "$TOKEN" ] && break
        sleep 1
    done
    CA_CERT=$(kubectl get secret "$SECRET_NAME" -n "$NAMESPACE" -o jsonpath='{.data.ca\.crt}')
    echo -e "${GREEN}✓${NC} Created token secret '${SECRET_NAME}' (does not expire; delete it to revoke)"
fi

if [ -z "$TOKEN" ]; then
    echo -e "${RED}❌ Failed to get a token for service account '${SA_NAME}'.${NC}"
    exit 1
fi

echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${GREEN}  Credentials Ready!${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo ""
echo -e "${BLUE}API Server URL:${NC}"
echo "${API_SERVER}"
echo ""
echo -e "${BLUE}Bearer Token:${NC}"
echo "${TOKEN}"
echo ""
echo -e "${BLUE}CA Certificate:${NC}"
echo "${CA_CERT}"
echo ""
echo -e "${GREEN}✅ Setup complete! Add these credentials in the Velero Dashboard UI.${NC}"
