import { wsBaseUrl } from "./config";
import { getTokens } from "./auth";

export type RealtimeEvent = {
  type: string;
  [key: string]: unknown;
};

type Handler = (event: RealtimeEvent) => void;

class RealtimeClient {
  private ws: WebSocket | null = null;
  private handlers = new Set<Handler>();
  private heartbeat?: number;
  private reconnectTimer?: number;
  private queue: RealtimeEvent[] = [];

  connect() {
    if (this.ws || typeof window === "undefined") return;
    const tokens = getTokens();
    if (!tokens?.access) return;

    const url = `${wsBaseUrl()}/ws?token=${tokens.access}`;
    const ws = new WebSocket(url);
    this.ws = ws;

    ws.onopen = () => {
      if (this.queue.length === 0) return;
      const pending = [...this.queue];
      this.queue = [];
      pending.forEach((evt) => this.send(evt));
    };

    ws.onmessage = (event) => {
      try {
        const payload = JSON.parse(event.data) as RealtimeEvent;
        this.handlers.forEach((handler) => handler(payload));
      } catch {
        return;
      }
    };

    ws.onclose = () => {
      this.cleanup();
      this.reconnectTimer = window.setTimeout(() => this.connect(), 3000);
    };

    this.heartbeat = window.setInterval(() => {
      this.send({ type: "presence.heartbeat" });
    }, 15000);
  }

  subscribe(handler: Handler) {
    this.connect();
    this.handlers.add(handler);
    return () => {
      this.handlers.delete(handler);
    };
  }

  send(event: RealtimeEvent) {
    if (!this.ws) {
      this.queue.push(event);
      this.connect();
      return;
    }
    if (this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(event));
      return;
    }
    this.queue.push(event);
  }

  private cleanup() {
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
    if (this.heartbeat) {
      window.clearInterval(this.heartbeat);
    }
  }
}

export const realtime = new RealtimeClient();
