"use client";

import { useRef, useEffect } from "react";
import { X } from "lucide-react";
import type { StreamEvent } from "@/lib/types";
import { formatStreamPayload, streamEventClass } from "@/lib/ws";

interface LogPanelProps {
  events: StreamEvent[];
  streamStatus: string;
  onClear?: () => void;
  onReconnect?: () => void;
  onClose?: () => void;
}

const TYPE_LABELS: Record<string, string> = {
  agent_thinking: "thinking",
  build_log: "build",
  app_stdout: "stdout",
  session_state: "state",
  error: "error",
  output_truncated: "truncated",
};

const STATUS_LABELS: Record<string, string> = {
  open: "Connected",
  connecting: "Connecting",
  reconnecting: "Waiting for updates",
  closed: "Disconnected",
  error: "Connection error",
};

const STATUS_TONES: Record<string, string> = {
  open: "ok",
  connecting: "warn",
  reconnecting: "warn",
  closed: "danger",
  error: "danger",
};

function time(ts: number): string {
  if (!ts) return "";
  try {
    return new Date(ts).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
  } catch {
    return "";
  }
}

export function LogPanel({
  events,
  streamStatus,
  onClear,
  onReconnect,
  onClose,
}: LogPanelProps) {
  const bottomRef = useRef<HTMLDivElement>(null);
  const truncated = events.some((ev) => ev.type === "output_truncated");
  const showReconnect =
    Boolean(onReconnect) &&
    (streamStatus === "error" || streamStatus === "closed" || streamStatus === "reconnecting");

  useEffect(() => {
    const scroll = bottomRef.current?.parentElement;
    if (scroll) scroll.scrollTop = scroll.scrollHeight;
  }, [events.length]);

  return (
    <section className="log-panel" aria-label="Activity log">
      <div className="studio-log-head">
        <h3>
          Activity log
          <span className="studio-log-count">{events.length}</span>
        </h3>
        <div className="studio-log-actions">
          <span className="studio-log-status">
            <span className="sy-dot" data-tone={STATUS_TONES[streamStatus] ?? "idle"} aria-hidden />
            {STATUS_LABELS[streamStatus] ?? streamStatus}
          </span>
          {showReconnect && (
            <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" onClick={onReconnect}>
              Refresh updates
            </button>
          )}
          {onClear && (
            <button
              type="button"
              className="sy-btn sy-btn--ghost sy-btn--sm"
              onClick={onClear}
              disabled={events.length === 0}
            >
              Clear
            </button>
          )}
          {onClose && (
            <button
              type="button"
              className="sy-btn sy-btn--ghost sy-btn--sm sy-btn--icon"
              aria-label="Close activity log"
              onClick={onClose}
            >
              <X aria-hidden />
            </button>
          )}
        </div>
      </div>
      {truncated && (
        <p className="studio-log-truncated" role="status">
          Older lines were dropped to keep the stream responsive.
        </p>
      )}
      <div className="log-scroll" tabIndex={0} aria-label="Log lines">
        {events.length === 0 ? (
          <p className="log-empty">Nothing yet. Build output, server logs, and agent state changes appear here.</p>
        ) : (
          events.map((ev, i) => (
            <div key={`${ev.ts}-${i}`} className={`log-line ${streamEventClass(ev.type)}`}>
              <span className="log-time">{time(ev.ts)}</span>
              <span className="log-type">{TYPE_LABELS[ev.type] ?? ev.type}</span>
              <span className="log-text">{formatStreamPayload(ev)}</span>
            </div>
          ))
        )}
        <div ref={bottomRef} />
      </div>
    </section>
  );
}
