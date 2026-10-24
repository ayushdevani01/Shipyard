import { StreamEvent } from "./types";

export type StreamHandler = (event: StreamEvent) => void;
export type WsStatus =
  "connecting" | "reconnecting" | "open" | "closed" | "error";
export type StatusHandler = (status: WsStatus) => void;

const BASE_DELAY_MS = 500;
const MAX_DELAY_MS = 30_000;
const MAX_RECONNECT_ATTEMPTS = 15;

/** Client-side ring so the Logs panel stays responsive under heavy streams. */
export const MAX_LOG_EVENTS = 2000;

function reconnectDelay(attempt: number): number {
  const exponential = Math.min(MAX_DELAY_MS, BASE_DELAY_MS * 2 ** attempt);
  const jitter = Math.random() * BASE_DELAY_MS;
  return Math.min(MAX_DELAY_MS, exponential + jitter);
}

export class SessionWebSocket {
  private ws: WebSocket | null = null;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private closed = false;
  private reconnectAttempts = 0;
  /** Bumped so a stale socket's onclose cannot clobber a newer connection. */
  private generation = 0;
  private lastSeq = 0;

  constructor(
    private url: string,
    private onEvent: StreamHandler,
    private onStatus?: StatusHandler,
  ) {}

  connect(): void {
    this.clearReconnectTimer();
    this.closed = false;
    this.onStatus?.("connecting");
    this.openSocket();
  }

  /**
   * Force a fresh handshake (e.g. after max auto-reconnect failures).
   * Authentication stays in the HttpOnly session cookie, never the URL.
   */
  reconnect(url?: string): void {
    if (url) this.url = url;
    this.clearReconnectTimer();
    this.reconnectAttempts = 0;
    this.detachSocket();
    this.closed = false;
    this.onStatus?.("connecting");
    this.openSocket();
  }

  private openSocket(): void {
    const gen = ++this.generation;
    const target = new URL(this.url);
    target.searchParams.set("after", String(this.lastSeq));
    const socket = new WebSocket(target);
    this.ws = socket;

    socket.onopen = () => {
      if (gen !== this.generation) return;
      this.reconnectAttempts = 0;
      this.onStatus?.("open");
    };

    socket.onmessage = (msg) => {
      if (gen !== this.generation) return;
      try {
        const event = JSON.parse(msg.data as string) as StreamEvent;
        this.lastSeq = Math.max(this.lastSeq, event.seq ?? 0);
        this.onEvent(event);
      } catch {
        console.warn("SessionWebSocket: malformed frame, skipping");
      }
    };

    socket.onerror = () => {
      if (gen !== this.generation) return;
      this.onStatus?.("error");
    };

    socket.onclose = () => {
      if (gen !== this.generation) return;
      this.ws = null;
      if (this.closed) {
        this.onStatus?.("closed");
        return;
      }
      this.scheduleReconnect();
    };
  }

  private detachSocket(): void {
    const old = this.ws;
    this.ws = null;
    this.generation++;
    if (!old) return;
    old.onopen = null;
    old.onmessage = null;
    old.onerror = null;
    old.onclose = null;
    try {
      old.close();
    } catch {
      /* ignore */
    }
  }

  private scheduleReconnect(): void {
    if (this.closed) return;
    if (this.reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
      this.onStatus?.("error");
      return;
    }
    this.onStatus?.("reconnecting");
    const delay = reconnectDelay(this.reconnectAttempts);
    this.reconnectAttempts++;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      if (!this.closed) {
        this.connect();
      }
    }, delay);
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }

  disconnect(): void {
    this.closed = true;
    this.clearReconnectTimer();
    this.detachSocket();
    this.onStatus?.("closed");
  }
}

/** Append a stream event, trimming on hard cap / output_truncated (UI backpressure). */
export function appendStreamEvent(
  prev: StreamEvent[],
  event: StreamEvent,
): StreamEvent[] {
  if (event.id && prev.some((existing) => existing.id === event.id))
    return prev;
  const next = [...prev, event];
  next.sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
  if (event.type === "output_truncated") {
    // Mirror server drop-mode: keep a recent window so the panel stays usable.
    return next.slice(-Math.floor(MAX_LOG_EVENTS / 2));
  }
  if (next.length > MAX_LOG_EVENTS) {
    return next.slice(-MAX_LOG_EVENTS);
  }
  return next;
}

export function formatStreamPayload(event: StreamEvent): string {
  if (event.type === "output_truncated") {
    const p = event.payload;
    if (typeof p === "string" && p.trim()) {
      if (p === "buffer_cap_exceeded") {
        return "Stream buffer exceeded 5MB — further output dropped until catch-up.";
      }
      return p;
    }
    if (p && typeof p === "object") {
      const obj = p as Record<string, unknown>;
      // Hub / gRPC AgentEvent use {text}; older fixtures used {reason}.
      if (typeof obj.text === "string" && obj.text.trim()) {
        if (obj.text === "buffer_cap_exceeded") {
          return "Stream buffer exceeded 5MB — further output dropped until catch-up.";
        }
        return obj.text;
      }
      if (typeof obj.reason === "string") {
        if (obj.reason === "buffer_cap_exceeded") {
          return "Stream buffer exceeded 5MB — further output dropped until catch-up.";
        }
        return `Output truncated: ${obj.reason}`;
      }
    }
    return "Output truncated due to backpressure.";
  }

  const p = event.payload;
  if (typeof p === "string") return p;
  if (p && typeof p === "object") {
    const obj = p as Record<string, unknown>;
    if (typeof obj.text === "string") return obj.text;
    if (typeof obj.line === "string") return obj.line;
    if (typeof obj.message === "string") return obj.message;
    // session_state uses `state`; older frames may use `status`
    if (typeof obj.state === "string") {
      const preview =
        typeof obj.preview_url === "string" && obj.preview_url
          ? ` · ${obj.preview_url}`
          : "";
      return `${obj.state}${preview}`;
    }
    if (typeof obj.status === "string") return obj.status;
    if (typeof obj.reason === "string") return obj.reason;
    return JSON.stringify(p);
  }
  return String(p ?? "");
}

export function streamEventClass(type: StreamEvent["type"]): string {
  switch (type) {
    case "agent_thinking":
      return "log-thinking";
    case "build_log":
      return "log-build";
    case "app_stdout":
      return "log-stdout";
    case "session_state":
      return "log-state";
    case "error":
      return "log-error";
    case "output_truncated":
      return "log-truncated";
    default:
      return "log-default";
  }
}
