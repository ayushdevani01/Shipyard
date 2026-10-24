"use client";

import {
  Bot,
  Check,
  CircleAlert,
  Loader2,
  Square,
  ArrowUpRight,
} from "lucide-react";
import { Streamdown } from "streamdown";
import type { AgentPart } from "@/lib/agent-state";
import { subagentView } from "@/lib/subagent";
import { Badge } from "@/components/ui/badge";
import {
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
} from "@/components/ui/trace";
import {
  CodeBlock,
  CodeBlockContent,
  CodeBlockHeader,
  CodeBlockTitle,
} from "@/components/ui/code-block";

const resultComponents = {
  img: ({ alt }: React.ComponentProps<"img">) => (
    <span>[Image: {alt ?? "attachment"}]</span>
  ),
};

export function AgentSubtask({
  part,
  onOpen,
}: {
  part: AgentPart;
  onOpen?: (part: AgentPart) => void;
}) {
  const task = subagentView(part);
  const StatusIcon = task.busy
    ? Loader2
    : task.failed
      ? CircleAlert
      : task.stopped
        ? Square
        : task.completed
          ? Check
          : Bot;
  return (
    <section
      aria-label={`Subagent: ${task.title}`}
      className="min-w-0 rounded-lg border border-border bg-muted/20 p-3"
    >
      <button
        type="button"
        className="flex w-full min-w-0 items-start gap-2 text-left disabled:cursor-default"
        disabled={!task.sessionID || !onOpen}
        onClick={() => onOpen?.(part)}
        aria-label={`Open subagent chat: ${task.title}`}
      >
        <Bot
          aria-hidden
          className="mt-0.5 size-3.5 shrink-0 text-muted-foreground"
        />
        <div className="min-w-0 flex-1">
          <h3 className="break-words text-xs font-medium text-foreground">
            {task.title}
          </h3>
          <p className="mt-0.5 text-[10px] text-muted-foreground">
            {task.agent} agent
          </p>
        </div>
        <Badge
          variant="outline"
          className="shrink-0 gap-1 text-[9px]"
          aria-live="polite"
        >
          <StatusIcon
            aria-hidden
            className={task.busy ? "size-3 animate-spin" : "size-3"}
          />
          {task.label}
        </Badge>
        {task.sessionID && onOpen ? (
          <ArrowUpRight className="size-3.5 shrink-0 text-muted-foreground" />
        ) : null}
      </button>
      {task.result ? (
        <div
          className={`mt-2 max-h-80 overflow-auto break-words ${task.failed ? "text-destructive" : "text-foreground"}`}
        >
          <Streamdown
            skipHtml
            components={resultComponents}
            className="agent-markdown text-xs leading-6"
          >
            {task.result.slice(0, 32000)}
          </Streamdown>
          {task.result.length > 32000 ? (
            <p className="text-[10px] text-muted-foreground">
              Result shortened in this view.
            </p>
          ) : null}
        </div>
      ) : (
        <p className="mt-2 text-xs text-muted-foreground">
          {task.busy
            ? "Waiting for this agent’s result…"
            : task.stopped
              ? "This agent was stopped."
              : task.failed
                ? "This agent could not finish its task."
                : task.completed
                  ? "No text result was returned."
                  : "This task has been delegated."}
        </p>
      )}
      <TraceCollapsible className="mt-2">
        <TraceCollapsibleTrigger className="text-[10px]">
          Task details
        </TraceCollapsibleTrigger>
        <TraceCollapsibleContent>
          {task.prompt ? (
            <p className="whitespace-pre-wrap text-xs leading-6">
              {task.prompt}
            </p>
          ) : (
            <p className="text-xs">No task prompt was provided.</p>
          )}
          <TraceCollapsible className="mt-2">
            <TraceCollapsibleTrigger className="text-[10px]">
              Technical details
            </TraceCollapsibleTrigger>
            <TraceCollapsibleContent>
              <CodeBlock size="sm">
                <CodeBlockHeader>
                  <CodeBlockTitle>Native subagent details</CodeBlockTitle>
                </CodeBlockHeader>
                <CodeBlockContent className="max-h-64">
                  {JSON.stringify(task.details, null, 2).slice(0, 32000)}
                </CodeBlockContent>
              </CodeBlock>
            </TraceCollapsibleContent>
          </TraceCollapsible>
        </TraceCollapsibleContent>
      </TraceCollapsible>
    </section>
  );
}
