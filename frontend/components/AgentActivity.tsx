"use client";

import { useState } from "react";
import {
  ChartPieIcon,
  ChevronDownIcon,
  CircleCheckIcon,
  CircleDotIcon,
  CircleIcon,
  CircleMinusIcon,
  FileDiffIcon,
  ListTodoIcon,
  SquareArrowOutUpRightIcon,
} from "lucide-react";
import type { AgentState } from "@/lib/agent-state";
import { OutputBlock } from "@/components/AgentTurn";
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

type Section = "plan" | "files" | null;

export function AgentActivity({
  state,
  contextLimit,
  onOpenFile,
}: AgentActivityProps) {
  const [open, setOpen] = useState<Section>(null);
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
  const added = state.diffs.reduce((sum, diff) => sum + count(diff.additions), 0);
  const removed = state.diffs.reduce((sum, diff) => sum + count(diff.deletions), 0);

  if (!tokens && state.todos.length === 0 && state.diffs.length === 0)
    return null;

  const toggle = (section: Exclude<Section, null>) =>
    setOpen((current) => (current === section ? null : section));

  return (
    <section className="studio-activity" aria-label="Agent activity and context">
      <div className="studio-activity-bar">
        {state.todos.length > 0 && (
          <button
            type="button"
            className="studio-activity-pill"
            aria-expanded={open === "plan"}
            aria-controls="studio-activity-plan"
            onClick={() => toggle("plan")}
          >
            <ListTodoIcon aria-hidden />
            Plan
            <span className="studio-activity-figure">
              {completed}/{state.todos.length}
            </span>
            <ChevronDownIcon aria-hidden className="studio-activity-caret" />
          </button>
        )}
        {state.diffs.length > 0 && (
          <button
            type="button"
            className="studio-activity-pill"
            aria-expanded={open === "files"}
            aria-controls="studio-activity-files"
            onClick={() => toggle("files")}
          >
            <FileDiffIcon aria-hidden />
            {state.diffs.length} {state.diffs.length === 1 ? "file" : "files"}
            <span className="studio-diffstat" aria-label={`${added} lines added, ${removed} lines removed`}>
              <span className="is-add">+{added}</span>
              <span className="is-del">−{removed}</span>
            </span>
            <ChevronDownIcon aria-hidden className="studio-activity-caret" />
          </button>
        )}
        {tokens ? (
          <Popover>
            <PopoverTrigger
              render={<button type="button" className="studio-activity-pill is-quiet" />}
            >
              <ChartPieIcon aria-hidden />
              {percent === undefined
                ? `${formatTokens(used)} tokens`
                : `${percent}% of context`}
            </PopoverTrigger>
            <PopoverContent
              side="top"
              align="start"
              className="studio-usage"
            >
              <PopoverTitle className="studio-usage-title">
                Latest step usage
              </PopoverTitle>
              <div className="studio-usage-total">
                <span>{formatTokens(used)} tokens</span>
                {knownLimit ? (
                  <span>of {formatTokens(contextLimit)} context</span>
                ) : null}
              </div>
              {percent !== undefined ? (
                <Progress
                  value={Math.min(100, percent)}
                  aria-label="Estimated context window used"
                />
              ) : null}
              <dl className="studio-usage-rows">
                {rows.map((row) => (
                  <div key={row.label}>
                    <dt>{row.label}</dt>
                    <dd>{row.value.toLocaleString()}</dd>
                  </div>
                ))}
              </dl>
              <p className="studio-usage-note">
                As reported by OpenCode for the latest step, not a running
                total. Providers count context differently.
                {!knownLimit
                  ? " This model didn’t report a context limit, so there’s no percentage."
                  : ""}
              </p>
            </PopoverContent>
          </Popover>
        ) : null}
        {costs.length > 0 ? (
          <span
            className="studio-activity-cost"
            title="Sum of costs reported by OpenCode, not your final bill"
          >
            ${reportedCost.toFixed(4)}
          </span>
        ) : null}
      </div>

      {open === "plan" && state.todos.length > 0 ? (
        <Trace id="studio-activity-plan" className="studio-activity-list">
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
                className={done ? "studio-todo is-done" : "studio-todo"}
                status={
                  running ? "running" : done || cancelled ? undefined : "pending"
                }
              >
                <TraceIcon>
                  <Icon className="size-3.5" />
                </TraceIcon>
                <TraceTitle
                  className={`whitespace-normal${cancelled ? " line-through" : ""}`}
                >
                  {todo.content}
                </TraceTitle>
                {cancelled ? (
                  <TraceDescription>Cancelled</TraceDescription>
                ) : null}
              </TraceLine>
            );
          })}
        </Trace>
      ) : null}

      {state.diffs.length > 0 ? (
        <div id="studio-activity-files" hidden={open !== "files"}>
          <Trace className="studio-activity-list">
            {state.diffs.map((diff, index) => (
              <TraceCollapsible key={`${diff.file}:${index}`}>
                <div className="studio-file-row">
                  <TraceCollapsibleTrigger className="studio-tool">
                    <TraceLine>
                      <TraceTitle className="studio-tool-subject is-code" title={diff.file}>
                        {diff.file}
                      </TraceTitle>
                      <TraceDescription className="studio-diffstat">
                        <span className="is-add">+{count(diff.additions)}</span>
                        <span className="is-del">−{count(diff.deletions)}</span>
                      </TraceDescription>
                    </TraceLine>
                  </TraceCollapsibleTrigger>
                  {onOpenFile && safeWorkspaceFile(diff.file) ? (
                    <button
                      type="button"
                      className="sy-btn sy-btn--ghost sy-btn--sm sy-btn--icon"
                      aria-label={`Open ${diff.file}`}
                      title="Open in the editor"
                      onClick={() => onOpenFile(diff.file)}
                    >
                      <SquareArrowOutUpRightIcon aria-hidden />
                    </button>
                  ) : null}
                </div>
                <TraceCollapsibleContent>
                  {diff.patch ? (
                    <OutputBlock value={diff.patch} title={diff.file} diff />
                  ) : diff.before || diff.after ? (
                    <div className="flex min-w-0 flex-col">
                      <OutputBlock value={diff.before ?? ""} title="Before" />
                      <OutputBlock value={diff.after ?? ""} title="After" />
                    </div>
                  ) : (
                    <p className="studio-tool-empty">
                      OpenCode reported this change without its contents. Open
                      the file to see it.
                    </p>
                  )}
                </TraceCollapsibleContent>
              </TraceCollapsible>
            ))}
          </Trace>
        </div>
      ) : null}
    </section>
  );
}
