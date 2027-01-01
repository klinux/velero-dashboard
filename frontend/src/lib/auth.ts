import { create } from "zustand";

export type Role = "viewer" | "operator" | "admin";
export type AuthMode = "none" | "basic" | "oidc";

// The session itself lives in an HttpOnly cookie that scripts can't read.
// This store only holds who is signed in and the session's CSRF token, in
// memory; after a reload both are fetched again from /api/auth/me.
interface AuthState {
  username: string | null;
  role: Role | null;
  csrfToken: string | null;
  authMode: AuthMode | null;
  isAuthenticated: boolean;

  setAuth: (username: string, role: Role, csrfToken?: string | null) => void;
  setAuthMode: (mode: AuthMode) => void;
  logout: () => void;
  initialize: () => void;
}

// Keys used by versions that kept the session token in localStorage.
const LEGACY_KEYS = ["velero_token", "velero_username", "velero_role"];

export const useAuthStore = create<AuthState>((set) => ({
  username: null,
  role: null,
  csrfToken: null,
  authMode: null,
  isAuthenticated: false,

  setAuth: (username, role, csrfToken = null) =>
    set({ username, role, csrfToken, isAuthenticated: true }),

  setAuthMode: (mode) => set({ authMode: mode }),

  logout: () =>
    set({ username: null, role: null, csrfToken: null, isAuthenticated: false }),

  initialize: () => {
    if (typeof window === "undefined") return;
    // Drop tokens left behind by older versions.
    for (const key of LEGACY_KEYS) {
      try {
        window.localStorage?.removeItem(key);
      } catch {
        // storage unavailable (private mode, tests): nothing to clean
      }
    }
  },
}));

export function hasRole(userRole: Role | null, requiredRole: Role): boolean {
  const levels: Record<Role, number> = { viewer: 1, operator: 2, admin: 3 };
  if (!userRole) return false;
  return levels[userRole] >= levels[requiredRole];
}
