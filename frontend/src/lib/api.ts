import type {
  Backup,
  Restore,
  Schedule,
  BackupStorageLocation,
  VolumeSnapshotLocation,
  DashboardStats,
  CreateBackupRequest,
  CreateRestoreRequest,
  CreateScheduleRequest,
  CreateBackupStorageLocationRequest,
  CreateVolumeSnapshotLocationRequest,
  UpdateBackupStorageLocationRequest,
  UpdateVolumeSnapshotLocationRequest,
  Cluster,
  CreateClusterRequest,
  UpdateClusterRequest,
  WebhookConfig,
  CreateWebhookRequest,
  UpdateWebhookRequest,
  CrossClusterBackup,
  CrossClusterRestoreRequest,
  UpdateScheduleRequest,
} from "./types";

import { useAuthStore } from "./auth";

const API_BASE = process.env.NEXT_PUBLIC_API_URL || "";

const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

// Error from the API, with the HTTP status (0 when the request never got a
// response, e.g. the backend is unreachable) and, when the backend sent one,
// its error code. A proxy or load balancer can answer with the same status
// (e.g. 503) without reaching the backend, so decisions that depend on what
// the backend did must check the code, not just the status.
export class ApiError extends Error {
  constructor(message: string, public status: number, public code?: string) {
    super(message);
    this.name = "ApiError";
  }
}

// Error codes sent by the backend in the JSON "code" field.
export const ERROR_CODES = {
  // Logout or admin revocation: enforced by the replica that answered, but
  // not saved yet (the backend retries), so other replicas may lag.
  REVOCATION_PENDING: "REVOCATION_PENDING",
  // The backend can't check sessions yet; retry shortly.
  SESSIONS_UNAVAILABLE: "SESSIONS_UNAVAILABLE",
} as const;

// Sends a request with the session cookie. State-changing requests also carry
// the session's CSRF token, which the backend requires for cookie sessions.
async function request(path: string, init?: RequestInit): Promise<Response> {
  const method = (init?.method || "GET").toUpperCase();
  const headers: Record<string, string> = {
    ...((init?.headers as Record<string, string>) || {}),
  };
  const csrfToken = useAuthStore.getState().csrfToken;
  if (csrfToken && !SAFE_METHODS.has(method)) {
    headers["X-CSRF-Token"] = csrfToken;
  }

  let res: Response;
  try {
    res = await fetch(`${API_BASE}/api${path}`, {
      ...init,
      headers,
      credentials: "include",
    });
  } catch (err) {
    throw new ApiError(err instanceof Error ? err.message : "Network error", 0);
  }

  if (res.status === 401) {
    useAuthStore.getState().logout();
    if (
      typeof window !== "undefined" &&
      window.location.pathname !== "/login" &&
      window.location.pathname !== "/auth/callback"
    ) {
      window.location.href = "/login";
    }
    throw new ApiError("Session expired", 401);
  }
  return res;
}

async function fetchJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await request(path, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...((init?.headers as Record<string, string>) || {}),
    },
  });

  return readJSON<T>(res);
}

async function readJSON<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new ApiError(
      body.error || `Request failed: ${res.status}`,
      res.status,
      typeof body.code === "string" ? body.code : undefined,
    );
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return res.json();
}

async function fetchText(path: string): Promise<string> {
  const res = await request(path);
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new ApiError(text || `Failed to fetch logs: ${res.statusText}`, res.status);
  }
  return res.text();
}

// Helper to add ?cluster=id parameter to API paths
function addClusterParam(path: string, clusterId?: string): string {
  if (!clusterId) return path;
  const separator = path.includes("?") ? "&" : "?";
  return `${path}${separator}cluster=${encodeURIComponent(clusterId)}`;
}

// Auth
export const getAuthConfig = () =>
  fetchJSON<{ mode: string }>("/auth/config");

// Sets the HttpOnly session cookie and returns the CSRF token for it.
export const loginBasic = (username: string, password: string) =>
  fetchJSON<{ username: string; role: string; csrfToken: string }>("/auth/login", {
    method: "POST",
    body: JSON.stringify({ username, password }),
  });

export const getMe = () =>
  fetchJSON<{ username: string; email?: string; role: string; csrfToken?: string }>("/auth/me");

// Revokes the session on the server and clears the cookie.
export const logoutSession = () =>
  fetchJSON<void>("/auth/logout", { method: "POST" });

// What a failed logoutSession() means for the user:
// - "gone": the session was already invalid (401), sign out locally.
// - "pending": the backend signed the session out but is still saving it
//   (503 with REVOCATION_PENDING), sign out locally and warn.
// - "unconfirmed": anything else, including a 503 from a proxy or load
//   balancer, the session may still be active, so stay signed in.
export type LogoutFailure = "gone" | "pending" | "unconfirmed";

export function classifyLogoutError(err: unknown): LogoutFailure {
  if (!(err instanceof ApiError)) return "unconfirmed";
  if (err.status === 401) return "gone";
  if (err.status === 503 && err.code === ERROR_CODES.REVOCATION_PENDING) return "pending";
  return "unconfirmed";
}

// Admin: sign out sessions, of one user (by stable subject or by username)
// or of everyone. Sessions started after this keep working.
export type RevokeSessionsTarget = { subject: string } | { username: string } | { all: true };

export async function revokeSessions(target: RevokeSessionsTarget) {
  const res = await request("/auth/sessions/revoke", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(target),
  });
  // The responding replica cleared our cookie. AuthGuard handles navigation
  // without reloading the page, so a pending-write warning stays visible.
  if (res.headers.get("X-Session-Revoked") === "true") {
    useAuthStore.getState().logout();
  }
  return readJSON<void>(res);
}

// Short-lived ticket used only to open the WebSocket connection.
export const getWSTicket = () =>
  fetchJSON<{ ticket: string }>("/auth/ws-ticket");

// Clusters
export const listClusters = () => fetchJSON<Cluster[]>("/clusters");
export const getCluster = (id: string) => fetchJSON<Cluster>(`/clusters/${id}`);
export const createCluster = (data: CreateClusterRequest) =>
  fetchJSON<Cluster>("/clusters", { method: "POST", body: JSON.stringify(data) });
export const updateCluster = (id: string, data: UpdateClusterRequest) =>
  fetchJSON<Cluster>(`/clusters/${id}`, { method: "PATCH", body: JSON.stringify(data) });
export const deleteCluster = (id: string) =>
  fetchJSON<{ message: string }>(`/clusters/${id}`, { method: "DELETE" });

// Dashboard
export const getDashboardStats = (clusterId?: string) =>
  fetchJSON<DashboardStats>(addClusterParam("/dashboard/stats", clusterId));

// Backups
export const listBackups = (clusterId?: string) =>
  fetchJSON<Backup[]>(addClusterParam("/backups", clusterId));
export const getBackup = (name: string, clusterId?: string) =>
  fetchJSON<Backup>(addClusterParam(`/backups/${name}`, clusterId));
export const createBackup = (data: CreateBackupRequest, clusterId?: string) =>
  fetchJSON<Backup>(addClusterParam("/backups", clusterId), {
    method: "POST",
    body: JSON.stringify(data),
  });
export const deleteBackup = (name: string, clusterId?: string) =>
  fetchJSON<{ message: string }>(addClusterParam(`/backups/${name}`, clusterId), {
    method: "DELETE",
  });

export const getBackupLogs = (name: string, clusterId?: string): Promise<string> =>
  fetchText(addClusterParam(`/backups/${name}/logs`, clusterId));

export const compareBackups = (backup1: string, backup2: string, clusterId?: string) =>
  fetchJSON<import("./types").BackupComparisonResponse>(
    addClusterParam(
      `/backups/compare?backup1=${encodeURIComponent(backup1)}&backup2=${encodeURIComponent(backup2)}`,
      clusterId
    )
  );

// Restores
export const listRestores = (clusterId?: string) =>
  fetchJSON<Restore[]>(addClusterParam("/restores", clusterId));
export const getRestore = (name: string, clusterId?: string) =>
  fetchJSON<Restore>(addClusterParam(`/restores/${name}`, clusterId));
export const createRestore = (data: CreateRestoreRequest, clusterId?: string) =>
  fetchJSON<Restore>(addClusterParam("/restores", clusterId), {
    method: "POST",
    body: JSON.stringify(data),
  });
export const deleteRestore = (name: string, clusterId?: string) =>
  fetchJSON<{ message: string }>(addClusterParam(`/restores/${name}`, clusterId), {
    method: "DELETE",
  });

export const getRestoreLogs = (name: string, clusterId?: string): Promise<string> =>
  fetchText(addClusterParam(`/restores/${name}/logs`, clusterId));

// Schedules
export const listSchedules = (clusterId?: string) =>
  fetchJSON<Schedule[]>(addClusterParam("/schedules", clusterId));
export const getSchedule = (name: string, clusterId?: string) =>
  fetchJSON<Schedule>(addClusterParam(`/schedules/${name}`, clusterId));
export const createSchedule = (data: CreateScheduleRequest, clusterId?: string) =>
  fetchJSON<Schedule>(addClusterParam("/schedules", clusterId), {
    method: "POST",
    body: JSON.stringify(data),
  });
export const updateSchedule = (name: string, data: UpdateScheduleRequest, clusterId?: string) =>
  fetchJSON<Schedule>(addClusterParam(`/schedules/${name}`, clusterId), {
    method: "PATCH",
    body: JSON.stringify(data),
  });
export const deleteSchedule = (name: string, clusterId?: string) =>
  fetchJSON<{ message: string }>(addClusterParam(`/schedules/${name}`, clusterId), {
    method: "DELETE",
  });

// Settings
export const listBackupLocations = (clusterId?: string) =>
  fetchJSON<BackupStorageLocation[]>(
    addClusterParam("/settings/backup-locations", clusterId)
  );
export const createBackupLocation = (
  data: CreateBackupStorageLocationRequest,
  clusterId?: string
) =>
  fetchJSON<BackupStorageLocation>(
    addClusterParam("/settings/backup-locations", clusterId),
    {
      method: "POST",
      body: JSON.stringify(data),
    }
  );
export const deleteBackupLocation = (name: string, clusterId?: string) =>
  fetchJSON<{ message: string }>(
    addClusterParam(`/settings/backup-locations/${name}`, clusterId),
    {
      method: "DELETE",
    }
  );
export const updateBackupLocation = (
  name: string,
  data: UpdateBackupStorageLocationRequest,
  clusterId?: string
) =>
  fetchJSON<BackupStorageLocation>(
    addClusterParam(`/settings/backup-locations/${name}`, clusterId),
    {
      method: "PATCH",
      body: JSON.stringify(data),
    }
  );
export const listSnapshotLocations = (clusterId?: string) =>
  fetchJSON<VolumeSnapshotLocation[]>(
    addClusterParam("/settings/snapshot-locations", clusterId)
  );
export const createSnapshotLocation = (
  data: CreateVolumeSnapshotLocationRequest,
  clusterId?: string
) =>
  fetchJSON<VolumeSnapshotLocation>(
    addClusterParam("/settings/snapshot-locations", clusterId),
    {
      method: "POST",
      body: JSON.stringify(data),
    }
  );
export const deleteSnapshotLocation = (name: string, clusterId?: string) =>
  fetchJSON<{ message: string }>(
    addClusterParam(`/settings/snapshot-locations/${name}`, clusterId),
    {
      method: "DELETE",
    }
  );
export const updateSnapshotLocation = (
  name: string,
  data: UpdateVolumeSnapshotLocationRequest,
  clusterId?: string
) =>
  fetchJSON<VolumeSnapshotLocation>(
    addClusterParam(`/settings/snapshot-locations/${name}`, clusterId),
    {
      method: "PATCH",
      body: JSON.stringify(data),
    }
  );
export const getServerInfo = (clusterId?: string) =>
  fetchJSON<{ namespace: string; version: string }>(
    addClusterParam("/settings/server-info", clusterId)
  );

// Webhook Notifications
export const listWebhooks = () =>
  fetchJSON<WebhookConfig[]>("/notifications/webhooks");
export const createWebhook = (data: CreateWebhookRequest) =>
  fetchJSON<WebhookConfig>("/notifications/webhooks", {
    method: "POST",
    body: JSON.stringify(data),
  });
export const updateWebhook = (id: string, data: UpdateWebhookRequest) =>
  fetchJSON<WebhookConfig>(`/notifications/webhooks/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });
export const deleteWebhook = (id: string) =>
  fetchJSON<{ message: string }>(`/notifications/webhooks/${id}`, {
    method: "DELETE",
  });
export const testWebhook = (id: string) =>
  fetchJSON<{ message: string }>(`/notifications/webhooks/${id}/test`, {
    method: "POST",
  });

// Cross-Cluster
export const listSharedBackups = () =>
  fetchJSON<CrossClusterBackup[]>("/backups/shared");
export const createCrossClusterRestore = (data: CrossClusterRestoreRequest) =>
  fetchJSON<Restore>("/restores/cross-cluster", {
    method: "POST",
    body: JSON.stringify(data),
  });
