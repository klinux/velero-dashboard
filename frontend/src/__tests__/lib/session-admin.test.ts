import { describe, it, expect, beforeEach, vi } from "vitest";
import { ApiError, revokeSessions } from "@/lib/api";
import { classifyRevocationError, userRevocationTarget } from "@/lib/session-admin";
import { useAuthStore } from "@/lib/auth";

const mockFetch = vi.fn();
global.fetch = mockFetch;

describe("userRevocationTarget", () => {
  it("builds the body for the chosen field, trimmed", () => {
    expect(userRevocationTarget("username", "  bob ")).toEqual({ username: "bob" });
    expect(userRevocationTarget("subject", "https://idp#42")).toEqual({ subject: "https://idp#42" });
  });

  it("sends nothing for an empty value", () => {
    expect(userRevocationTarget("username", "   ")).toBeNull();
    expect(userRevocationTarget("subject", "")).toBeNull();
  });
});

describe("classifyRevocationError", () => {
  it("is pending only for the backend's REVOCATION_PENDING 503", () => {
    expect(classifyRevocationError(new ApiError("x", 503, "REVOCATION_PENDING"))).toBe("pending");
    expect(classifyRevocationError(new ApiError("proxy", 503))).toBe("failed");
    expect(classifyRevocationError(new ApiError("x", 503, "SESSIONS_UNAVAILABLE"))).toBe("failed");
    expect(classifyRevocationError(new ApiError("x", 500))).toBe("failed");
    expect(classifyRevocationError(new ApiError("x", 403))).toBe("failed");
    expect(classifyRevocationError(new TypeError("Failed to fetch"))).toBe("failed");
  });
});

describe("revokeSessions", () => {
  beforeEach(() => {
    mockFetch.mockReset();
    useAuthStore.getState().setAuth("alice", "admin", "csrf-abc");
  });

  it("POSTs the target with the CSRF token", async () => {
    mockFetch.mockResolvedValueOnce({ ok: true, status: 204, json: async () => ({}) });
    await revokeSessions({ all: true });

    const [url, init] = mockFetch.mock.calls[0];
    expect(url).toBe("/api/auth/sessions/revoke");
    expect(init.method).toBe("POST");
    expect(init.credentials).toBe("include");
    expect(JSON.parse(init.body)).toEqual({ all: true });
    expect(init.headers).toMatchObject({ "X-CSRF-Token": "csrf-abc" });
  });

  it("surfaces a pending revocation", async () => {
    mockFetch.mockResolvedValueOnce({
      ok: false,
      status: 503,
      json: async () => ({ error: "saved later", code: "REVOCATION_PENDING" }),
    });
    const err = await revokeSessions({ username: "bob" }).catch((e) => e);
    expect(classifyRevocationError(err)).toBe("pending");
  });
});
