"use client";

import {
  ChartPieIcon,
  CircleCheckIcon,
  CircleDotIcon,
  CircleIcon,
  CircleMinusIcon,
  FileDiffIcon,
  FileTextIcon,
  ListTodoIcon,
  SquareArrowOutUpRightIcon,
} from "lucide-react";
import type { AgentState } from "@/lib/agent-state";
import { OutputBlock } from "@/components/AgentTurn";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Progress } from "@/components/ui/progress";
import {
  Trace,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceDescription,
  TraceIcon,
  TraceLine,
  TraceTitle,
} from "@/components/ui/trace";

interface AgentActivityProps {
  state: AgentState;
  contextLimit?: number;
  onOpenFile?: (path: string) => void;
}

function count(value?: number): number {
  return typeof value === "number" && Number.isFinite(value) && value >= 0
    ? value
    : 0;
}

function formatTokens(value: number): string {
  if (value < 1000) return value.toLocaleString();
  return `${(value / 1000).toFixed(value < 10000 ? 1 : 0)}k`;
}

function safeWorkspaceFile(file: string): boolean {
  return Boolean(file) && !/(^\/|:|\\|(^|\/)\.{1,2}(\/|$)|[\r\n\0])/.test(file);
}

export function AgentActivity({
  state,
  contextLimit,
  onOpenFile,
}: AgentActivityProps) {
  const latest = state.messages.findLast(
    (message) => message.role === "assistant" && message.tokens,
  );
  const tokens = latest?.tokens;
  const rows = tokens
    ? [
        { label: "Input", value: count(tokens.input) },
        { label: "Output", value: count(tokens.output) },
        { label: "Reasoning", value: count(tokens.reasoning) },
        { label: "Cache read", value: count(tokens.cache?.read) },
        { label: "Cache write", value: count(tokens.cache?.write) },
      ]
    : [];
  const used = rows.reduce((sum, row) => sum + row.value, 0);
  const knownLimit =
    typeof contextLimit === "number" &&
    Number.isFinite(contextLimit) &&
    contextLimit > 0;
  const percent = knownLimit
    ? Math.round((used / contextLimit) * 100)
    : undefined;
  const completed = state.todos.filter(
    (todo) => todo.status === "completed",
  ).length;
  const active = state.status === "running" || state.status === "busy";
  const costs = state.messages.filter(
    (message) =>
      typeof message.cost === "number" && Number.isFinite(message.cost),
  );
  const reportedCost = costs.reduce(
    (sum, message) => sum + count(message.cost),
    0,
  );

  if (!tokens && state.todos.length === 0 && state.diffs.length === 0)
    return null;

  return (
    <section
      className="flex max-h-[35vh] min-w-0 flex-col gap-3 overflow-y-auto border-t px-4 py-3"
      aria-label="Agent activity and context"
    >
      {tokens ? (
        <div className="flex items-center justify-between gap-2">
          <Popover>
            <PopoverTrigger
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="xs"
                  className="-ml-2 text-muted-foreground"
                />
              }
            >
              <ChartPieIcon />
              {percent === undefined
                ? `${formatTokens(used)} tokens`
                : `${percent}% context estimate`}
            </PopoverTrigger>
            <PopoverContent
              side="top"
              align="start"
              className="gap-3 p-4 text-xs"
            >
              <PopoverTitle className="text-xs">
                Latest reported step usage
              </PopoverTitle>
              <div className="flex items-center justify-between gap-3 tabular-nums">
                <span>{formatTokens(used)} tokens</span>
                {knownLimit ? (
                  <span className="text-muted-foreground">
                    {formatTokens(contextLimit)} context window
                  </span>
                ) : null}
              </div>
              {percent !== undefined ? (
                <Progress
                  value={Math.min(100, percent)}
                  aria-label="Estimated context window used"
                />
              ) : null}
              <dl className="grid grid-cols-2 gap-y-1 tabular-nums">
                {rows.map((row) => (
                  <div className="contents" key={row.label}>
                    <dt className="text-muted-foreground">{row.label}</dt>
                    <dd className="text-right">{row.value.toLocaleString()}</dd>
                  </div>
                ))}
              </dl>
              <p className="text-[10px] leading-4 text-muted-foreground">
                OpenCode-reported usage from the latest step, not a sum of every
                request. Context accounting varies by provider.
              </p>
              {!knownLimit ? (
                <p className="text-[10px] text-muted-foreground">
                  The model's context limit was not reported, so no percentage
                  is shown.
                </p>
              ) : null}
            </PopoverContent>
          </Popover>
          {costs.length > 0 ? (
            <span
              className="text-[10px] tabular-nums text-muted-foreground"
              title="Sum of costs reported by OpenCode, not your final bill"
            >
              ${reportedCost.toFixed(4)} reported
            </span>
          ) : null}
        </div>
      ) : null}

      {state.todos.length > 0 ? (
        <Trace>
          <TraceCollapsible defaultOpen>
            <TraceCollapsibleTrigger>
              <TraceLine>
                <TraceIcon>
                  <ListTodoIcon />
                </TraceIcon>
                <TraceTitle>Plan</TraceTitle>
                <TraceDescription className="text-[11px]">
                  {completed} of {state.todos.length} done
                </TraceDescription>
              </TraceLine>
            </TraceCollapsibleTrigger>
            <TraceCollapsibleContent>
              <Trace className="gap-1.5">
                {state.todos.map((todo, index) => {
                  const done = todo.status === "completed";
                  const cancelled = todo.status === "cancelled";
                  const running = active && todo.status === "in_progress";
                  const Icon = done
                    ? CircleCheckIcon
                    : cancelled
                      ? CircleMinusIcon
                      : todo.status === "in_progress"
                        ? CircleDotIcon
                        : CircleIcon;
                  return (
                    <TraceLine
                      key={todo.id || `${index}:${todo.content}`}
                      status={
                        running
                          ? "running"
                          : done || cancelled
                            ? undefined
                            : "pending"
                      }
                    >
                      <TraceIcon>
                        <Icon className="size-3.5" />
                      </TraceIcon>
                      <TraceTitle
                        className={`whitespace-normal text-xs${cancelled ? " line-through" : ""}`}
                      >
                        {todo.content}
                      </TraceTitle>
                      {cancelled ? (
                        <TraceDescription className="text-[10px]">
                          Cancelled
                        </TraceDescription>
                      ) : null}
                    </TraceLine>
                  );
                })}
              </Trace>
            </TraceCollapsibleContent>
          </TraceCollapsible>
        </Trace>
      ) : null}

      {state.diffs.length > 0 ? (
        <Trace>
          <TraceCollapsible>
            <TraceCollapsibleTrigger>
              <TraceLine>
                <TraceIcon>
                  <FileDiffIcon />
                </TraceIcon>
                <TraceTitle>
                  {state.diffs.length} changed{" "}
                  {state.diffs.length === 1 ? "file" : "files"}
                </TraceTitle>
              </TraceLine>
            </TraceCollapsibleTrigger>
            <TraceCollapsibleContent keepMounted>
              <Trace>
                {state.diffs.map((diff, index) => (
                  <TraceCollapsible key={`${diff.file}:${index}`}>
                    <div className="flex min-w-0 items-center gap-2">
                      <TraceCollapsibleTrigger className="min-w-0 flex-1">
                        <TraceLine>
                          <TraceIcon>
                            <FileTextIcon />
                          </TraceIcon>
                          <TraceTitle
                            className="font-mono text-[11px]"
                            title={diff.file}
                          >
                            {diff.file}
                          </TraceTitle>
                          <TraceDescription className="text-[10px]">
                            <span className="text-emerald-500">
                              +{count(diff.additions)}
                            </span>{" "}
                            <span className="text-destructive">
                              −{count(diff.deletions)}
                            </span>
                          </TraceDescription>
                        </TraceLine>
                      </TraceCollapsibleTrigger>
                      {onOpenFile && safeWorkspaceFile(diff.file) ? (
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-xs"
                          aria-label={`Open ${diff.file}`}
                          onClick={() => onOpenFile(diff.file)}
                        >
                          <SquareArrowOutUpRightIcon />
                        </Button>
                      ) : null}
                    </div>
                    <TraceCollapsibleContent>
                      {diff.patch ? (
                        <OutputBlock
                          value={diff.patch}
                          title={diff.file}
                          diff
                        />
                      ) : diff.before || diff.after ? (
                        <div className="flex min-w-0 flex-col">
                          <OutputBlock
                            value={diff.before ?? ""}
                            title="Before"
                          />
                          <OutputBlock value={diff.after ?? ""} title="After" />
                        </div>
                      ) : (
                        <p className="text-xs">
                          OpenCode reported a change but did not include its
                          contents.
                        </p>
                      )}
                    </TraceCollapsibleContent>
                  </TraceCollapsible>
                ))}
              </Trace>
            </TraceCollapsibleContent>
          </TraceCollapsible>
        </Trace>
      ) : null}
    </section>
  );
}
