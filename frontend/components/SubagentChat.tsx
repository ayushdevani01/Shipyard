"use client";

import { useEffect, useState } from "react";
import { Bot, Loader2, RotateCw, X } from "lucide-react";
import { readSubagent } from "@/lib/agent-api";
import {
  initialAgentState,
  projectAgentEvents,
  type AgentPart,
} from "@/lib/agent-state";
import { subagentView } from "@/lib/subagent";
import { AgentTurn } from "@/components/AgentTurn";
import { Button } from "@/components/ui/button";
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller";

export function SubagentChat({
  projectID,
  chatID,
  part,
  onClose,
  onOpenSubagent,
}: {
  projectID: string;
  chatID: string;
  part: AgentPart;
  onClose: () => void;
  onOpenSubagent: (part: AgentPart) => void;
}) {
  const task = subagentView(part);
  const [state, setState] = useState(initialAgentState);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    setState(initialAgentState);
    setLoading(true);
    setError("");
    const refresh = async () => {
      try {
        const events = await readSubagent(projectID, chatID, task.sessionID);
        if (disposed) return;
        const next = projectAgentEvents(events);
        setState(next);
        setError("");
        setLoading(false);
        if (next.status === "running" || next.status === "busy")
          timer = setTimeout(() => void refresh(), 1500);
      } catch (cause) {
        if (!disposed) {
          setLoading(false);
          setError(
            cause instanceof Error
              ? cause.message
              : "Could not load this agent’s chat.",
          );
        }
      }
    };
    void refresh();
    return () => {
      disposed = true;
      clearTimeout(timer);
    };
  }, [projectID, chatID, task.sessionID, retry]);
  return (
    <section className="agent-chat" aria-label="Read-only subagent chat">
      <header className="agent-chat-header">
        <div className="flex min-w-0 items-center gap-2">
          <Bot className="size-3.5 shrink-0" />
          <div className="min-w-0">
            <h2 className="truncate text-xs font-medium" title={task.title}>
              {task.title}
            </h2>
            <p className="text-[10px] text-muted-foreground">
              {task.agent} · Read-only
            </p>
          </div>
        </div>
        <div className="flex shrink-0 gap-1">
          <Button
            size="icon-xs"
            variant="ghost"
            aria-label="Refresh subagent chat"
            onClick={() => setRetry((value) => value + 1)}
          >
            <RotateCw />
          </Button>
          <Button
            size="icon-xs"
            variant="ghost"
            aria-label="Close subagent chat"
            onClick={onClose}
          >
            <X />
          </Button>
        </div>
      </header>
      <MessageScrollerProvider autoScroll>
        <MessageScroller className="min-h-0 flex-1">
          <MessageScrollerViewport aria-label="Subagent conversation">
            <MessageScrollerContent className="gap-5 p-4">
              {loading ? (
                <p
                  role="status"
                  className="flex gap-2 text-xs text-muted-foreground"
                >
                  <Loader2 className="size-3 animate-spin" />
                  Loading agent activity…
                </p>
              ) : null}
              {error ? (
                <p role="alert" className="text-xs text-destructive">
                  {error}
                </p>
              ) : null}
              {state.messages.map((message) => (
                <MessageScrollerItem key={message.id} messageId={message.id}>
                  <AgentTurn
                    message={message}
                    onOpenSubagent={onOpenSubagent}
                  />
                </MessageScrollerItem>
              ))}
              {!loading && !error && !state.messages.length ? (
                <p className="text-xs text-muted-foreground">
                  No activity has been recorded yet.
                </p>
              ) : null}
              {state.status === "running" ? (
                <p role="status" className="text-xs text-muted-foreground">
                  Thinking…
                </p>
              ) : null}
            </MessageScrollerContent>
          </MessageScrollerViewport>
          <MessageScrollerButton />
        </MessageScroller>
      </MessageScrollerProvider>
      <p className="border-t px-4 py-2 text-[10px] text-muted-foreground">
        Live activity from this task. Continue the conversation in your main
        chat.
      </p>
    </section>
  );
}
