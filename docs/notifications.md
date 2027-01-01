# Webhook Notifications

The dashboard can send alerts to external services when critical events occur:

| Event | Trigger |
|-------|---------|
| `backup_failed` | Backup enters "Failed" phase |
| `backup_partially_failed` | Backup enters "PartiallyFailed" phase |
| `restore_failed` | Restore enters "Failed" phase |
| `bsl_unavailable` | Backup Storage Location becomes "Unavailable" |

## Supported Webhook Types

| Type | Format |
|------|--------|
| **Slack** | Incoming webhook with color-coded attachments |
| **Microsoft Teams** | Adaptive Card format via webhook connector |
| **Discord** | Embed format with color-coded sidebar |
| **Generic Webhook** | Plain JSON POST for custom integrations |

## Configuration

Webhooks are managed via **Settings → Webhook Notifications** (admin-only). Each webhook can subscribe to specific events and be individually enabled/disabled. A "Send Test" button allows verifying connectivity.

Webhook configurations are stored in:
- **Production (Kubernetes):** ConfigMap for metadata + Secret for URLs (URLs contain auth tokens)
- **Development (local):** SQLite database. When `CLUSTER_ENCRYPTION_KEY` is set, webhook URLs are encrypted at rest (AES-256-GCM) and existing plaintext rows are encrypted on startup; without it they are stored in plaintext and a warning is logged

The storage backend is auto-detected based on the runtime environment.
