import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MantineProvider } from "@mantine/core";
import { SessionRevocation } from "@/components/session-revocation";
import { useAuthStore } from "@/lib/auth";
import { getMe, revokeSessions } from "@/lib/api";

vi.mock("@/lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api")>()),
  getMe: vi.fn(),
  revokeSessions: vi.fn(),
}));
vi.mock("@mantine/notifications", () => ({ notifications: { show: vi.fn() } }));

afterEach(() => {
  cleanup();
  useAuthStore.setState(useAuthStore.getInitialState());
  vi.unstubAllGlobals();
  vi.resetAllMocks();
});

it("submits a single revocation when Enter repeats while a request is pending", async () => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn(),
  }));
  vi.stubGlobal("ResizeObserver", class {
    observe() {}
    unobserve() {}
    disconnect() {}
  });
  useAuthStore.getState().setAuthMode("basic");
  useAuthStore.getState().setAuth("alice", "admin", "csrf");
  let finish!: () => void;
  vi.mocked(revokeSessions).mockReturnValue(new Promise<void>((resolve) => { finish = resolve; }));
  vi.mocked(getMe).mockResolvedValue({ username: "alice", role: "admin" });
  render(<MantineProvider env="test"><SessionRevocation /></MantineProvider>);

  const input = screen.getByRole("textbox", { name: "Username" });
  fireEvent.change(input, { target: { value: "  bob " } });
  fireEvent.keyDown(input, { key: "Enter" });
  fireEvent.keyDown(input, { key: "Enter" });
  expect(revokeSessions).toHaveBeenCalledTimes(1);
  expect(revokeSessions).toHaveBeenCalledWith({ username: "bob" });
  expect(input).toBeDisabled();
  finish();
  await waitFor(() => expect(input).toBeEnabled());
});
