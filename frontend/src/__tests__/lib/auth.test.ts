import { describe, it, expect, beforeEach, vi } from "vitest";
import { useAuthStore, hasRole } from "@/lib/auth";

describe("auth store", () => {
  beforeEach(() => useAuthStore.getState().logout());

  it("keeps the user and CSRF token in memory only", () => {
    const setItem = vi.fn();
    Object.defineProperty(window, "localStorage", {
      configurable: true,
      value: { setItem, removeItem: vi.fn(), getItem: vi.fn() },
    });

    useAuthStore.getState().setAuth("alice", "operator", "csrf-1");

    const s = useAuthStore.getState();
    expect(s.isAuthenticated).toBe(true);
    expect(s.username).toBe("alice");
    expect(s.csrfToken).toBe("csrf-1");
    expect(setItem).not.toHaveBeenCalled();
    expect(s).not.toHaveProperty("token");
  });

  it("logout clears everything", () => {
    useAuthStore.getState().setAuth("alice", "admin", "csrf-1");
    useAuthStore.getState().logout();
    const s = useAuthStore.getState();
    expect(s.isAuthenticated).toBe(false);
    expect(s.username).toBeNull();
    expect(s.csrfToken).toBeNull();
  });

  it("initialize removes tokens stored by older versions", () => {
    const removeItem = vi.fn();
    Object.defineProperty(window, "localStorage", {
      configurable: true,
      value: { setItem: vi.fn(), removeItem, getItem: vi.fn() },
    });

    useAuthStore.getState().initialize();

    expect(removeItem).toHaveBeenCalledWith("velero_token");
    expect(removeItem).toHaveBeenCalledWith("velero_username");
    expect(removeItem).toHaveBeenCalledWith("velero_role");
  });

  it("hasRole follows the role hierarchy", () => {
    expect(hasRole("admin", "operator")).toBe(true);
    expect(hasRole("viewer", "operator")).toBe(false);
    expect(hasRole(null, "viewer")).toBe(false);
  });
});
