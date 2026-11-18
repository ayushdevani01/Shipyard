"use client";

import { useRef, useEffect } from "react";
import { Terminal } from "lucide-react";
import type { StreamEvent } from "@/lib/types";
import { formatStreamPayload, streamEventClass } from "@/lib/ws";

interface LogPanelProps {
  events: StreamEvent[];
  wsStatus: string;
  onClear?: () => void;
  onReconnect?: () => void;
}

const TYPE_LABELS: Record<string, string> = {
  agent_thinking: "thinking",
  build_log: "build",
  app_stdout: "stdout",
  session_state: "state",
  error: "error",
  output_truncated: "truncated",
};

export function LogPanel({
  events,
  wsStatus,
  onClear,
  onReconnect,
}: LogPanelProps) {
  const bottomRef = useRef<HTMLDivElement>(null);
  const truncated = events.some((ev) => ev.type === "output_truncated");
  const showReconnect =
    Boolean(onReconnect) &&
    (wsStatus === "error" || wsStatus === "closed" || wsStatus === "reconnecting");

  useEffect(() => {
    const scroll = bottomRef.current?.parentElement;
    if (scroll) scroll.scrollTop = scroll.scrollHeight;
  }, [events.length]);

  return (
    <div className="log-panel">
      <div className="panel-header">
        <h3><Terminal size={14} /> Activity log</h3>
        <div className="log-panel-actions">
          {onClear && (
            <button
              type="button"
              className="btn-ghost btn-sm"
              onClick={onClear}
              disabled={events.length === 0}
            >
              Clear
            </button>
          )}
          {showReconnect && (
            <button
              type="button"
              className="btn-ghost btn-sm"
              onClick={onReconnect}
            >
              Reconnect
            </button>
          )}
          <span className={`ws-status ws-${wsStatus}`}>{wsStatus}</span>
        </div>
      </div>
      {truncated && (
        <div className="log-truncated-banner" role="status">
          Output truncated (backpressure) — older lines dropped to keep the stream
          usable.
        </div>
      )}
      <div className="log-scroll">
        {events.length === 0 ? (
          <p className="log-empty">Waiting for agent output…</p>
        ) : (
          events.map((ev, i) => (
            <div key={`${ev.ts}-${i}`} className={`log-line ${streamEventClass(ev.type)}`}>
              <span className="log-type">{TYPE_LABELS[ev.type] ?? ev.type}</span>
              <span className="log-text">{formatStreamPayload(ev)}</span>
            </div>
          ))
        )}
        <div ref={bottomRef} />
      </div>
    </div>
  );
}
