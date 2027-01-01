import type { WSEvent } from "./types";

type EventCallback = (event: WSEvent) => void;

export class WebSocketClient {
  private ws: WebSocket | null = null;
  private baseUrl: string;
  private closedByUser = false;
  private callbacks: Set<EventCallback> = new Set();
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private reconnectDelay = 2000;
  private maxReconnectDelay = 30000;

  constructor(url?: string) {
    const wsProtocol = typeof window !== "undefined" && window.location.protocol === "https:" ? "wss:" : "ws:";
    const wsHost = typeof window !== "undefined" ? window.location.host : "localhost:8080";
    this.baseUrl = url || `${wsProtocol}//${wsHost}/ws`;
  }

  // Read the token on every (re)connect so a reconnect never reuses a stale one.
  // It goes in the query string because browsers can't set headers on WebSockets.
  private buildUrl(): string {
    const token = typeof window !== "undefined" ? localStorage.getItem("velero_token") : null;
    if (token && token !== "none") {
      return `${this.baseUrl}?token=${encodeURIComponent(token)}`;
    }
    return this.baseUrl;
  }

  connect() {
    this.closedByUser = false;
    if (this.ws?.readyState === WebSocket.OPEN) return;

    try {
      const ws = new WebSocket(this.buildUrl());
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
