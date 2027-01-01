import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

const getWSTicket = vi.fn();
vi.mock("@/lib/api", () => ({ getWSTicket: () => getWSTicket() }));

class FakeWebSocket {
  static OPEN = 1;
  static CONNECTING = 0;
  static instances: FakeWebSocket[] = [];
  readyState = FakeWebSocket.CONNECTING;
  onopen: (() => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: ((e: { data: string }) => void) | null = null;
  constructor(public url: string) {
    FakeWebSocket.instances.push(this);
  }
  close() {
    this.readyState = 3;
    this.onclose?.();
  }
}

import { WebSocketClient } from "@/lib/ws";

const flush = () => new Promise((r) => setTimeout(r, 0));

beforeEach(() => {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  FakeWebSocket.instances = [];
  getWSTicket.mockReset();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("WebSocketClient", () => {
  it("connects with a short-lived ticket, never the session token", async () => {
    getWSTicket.mockResolvedValue({ ticket: "ticket-123" });
    const client = new WebSocketClient("ws://example/ws");
    client.connect();
    await flush();

    expect(FakeWebSocket.instances).toHaveLength(1);
    const url = FakeWebSocket.instances[0].url;
    // Only the ticket; the session token is never put in the URL.
    expect(url).toBe("ws://example/ws?ticket=ticket-123");
  });

  it("fetches a fresh ticket on every reconnect", async () => {
    vi.useFakeTimers();
    getWSTicket.mockResolvedValueOnce({ ticket: "t1" }).mockResolvedValueOnce({ ticket: "t2" });
    const client = new WebSocketClient("ws://example/ws");
    client.connect();
    await vi.runOnlyPendingTimersAsync();

    FakeWebSocket.instances[0].close(); // server dropped us
    await vi.advanceTimersByTimeAsync(5000);

    expect(FakeWebSocket.instances.map((w) => w.url)).toEqual([
      "ws://example/ws?ticket=t1",
      "ws://example/ws?ticket=t2",
    ]);
  });

  it("does not reconnect after an intentional disconnect", async () => {
    vi.useFakeTimers();
    getWSTicket.mockResolvedValue({ ticket: "t" });
    const client = new WebSocketClient("ws://example/ws");
    client.connect();
    await vi.runOnlyPendingTimersAsync();

    client.disconnect();
    await vi.advanceTimersByTimeAsync(60000);

    expect(FakeWebSocket.instances).toHaveLength(1);
  });

  it("does not open a socket if disconnected while the ticket is being fetched", async () => {
    let resolve!: (v: { ticket: string }) => void;
    getWSTicket.mockReturnValue(new Promise((r) => (resolve = r)));
    const client = new WebSocketClient("ws://example/ws");
    client.connect();
    client.disconnect();
    resolve({ ticket: "late" });
    await flush();

    expect(FakeWebSocket.instances).toHaveLength(0);
  });
});
