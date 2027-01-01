import type { WSEvent } from "./types";
import { getWSTicket } from "./api";

type EventCallback = (event: WSEvent) => void;

export class WebSocketClient {
  private ws: WebSocket | null = null;
  private baseUrl: string;
  private closedByUser = false;
  private connecting = false;
  private callbacks: Set<EventCallback> = new Set();
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private reconnectDelay = 2000;
  private maxReconnectDelay = 30000;

  constructor(url?: string) {
    const wsProtocol = typeof window !== "undefined" && window.location.protocol === "https:" ? "wss:" : "ws:";
    const wsHost = typeof window !== "undefined" ? window.location.host : "localhost:8080";
    this.baseUrl = url || `${wsProtocol}//${wsHost}/ws`;
  }

  // Browsers can't set headers on WebSockets, so the credential goes in the
  // URL. Use a fresh short-lived ticket per connection (never the session
  // token), so what ends up in proxy access logs expires in seconds.
  private async buildUrl(): Promise<string> {
    const { ticket } = await getWSTicket();
    return ticket ? `${this.baseUrl}?ticket=${encodeURIComponent(ticket)}` : this.baseUrl;
  }

  connect() {
    this.closedByUser = false;
    if (
      this.connecting ||
      this.ws?.readyState === WebSocket.OPEN ||
      this.ws?.readyState === WebSocket.CONNECTING
    ) {
      return;
    }

    this.connecting = true;
    this.buildUrl()
      .then((url) => {
        this.connecting = false;
        // disconnect() may have been called while the ticket was fetched.
        if (!this.closedByUser) this.open(url);
      })
      .catch(() => {
        this.connecting = false;
        if (!this.closedByUser) this.scheduleReconnect();
      });
  }

  private open(url: string) {
    try {
      const ws = new WebSocket(url);
      this.ws = ws;

      ws.onopen = () => {
        this.reconnectDelay = 2000;
      };

      ws.onmessage = (event) => {
        try {
          const data: WSEvent = JSON.parse(event.data);
          this.callbacks.forEach((cb) => cb(data));
        } catch {
          // ignore malformed messages
        }
      };

      ws.onclose = () => {
        // Only reconnect if this socket is still the current one and the
        // caller didn't ask to disconnect (e.g. on logout or unmount).
        if (this.closedByUser || this.ws !== ws) return;
        this.scheduleReconnect();
      };

      ws.onerror = () => {
        ws.close();
      };
    } catch {
      this.scheduleReconnect();
    }
  }

  disconnect() {
    this.closedByUser = true;
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    this.ws?.close();
    this.ws = null;
  }

  subscribe(callback: EventCallback) {
    this.callbacks.add(callback);
    return () => this.callbacks.delete(callback);
  }

  private scheduleReconnect() {
    if (this.reconnectTimer || this.closedByUser) return;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.reconnectDelay = Math.min(this.reconnectDelay * 1.5, this.maxReconnectDelay);
      this.connect();
    }, this.reconnectDelay);
  }
}
