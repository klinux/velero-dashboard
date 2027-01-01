import { ApiError, ERROR_CODES, type RevokeSessionsTarget } from "./api";

export type RevokeBy = "username" | "subject";

// The request body for signing out one user, or null if there is nothing to
// send. Surrounding whitespace is ignored, as the backend does.
export function userRevocationTarget(by: RevokeBy, value: string): RevokeSessionsTarget | null {
  const v = value.trim();
  if (!v) return null;
  return by === "subject" ? { subject: v } : { username: v };
}

// What a failed revokeSessions() means:
// - "pending": enforced by the replica that answered, not saved yet
//   (503 REVOCATION_PENDING); other replicas may lag until it is retried.
// - "failed": not confirmed (network error, proxy 5xx, 4xx...).
export function classifyRevocationError(err: unknown): "pending" | "failed" {
  return err instanceof ApiError && err.status === 503 && err.code === ERROR_CODES.REVOCATION_PENDING
    ? "pending"
    : "failed";
}
