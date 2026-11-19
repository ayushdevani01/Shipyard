"use client";

import { memo, useState } from "react";
import { Streamdown } from "streamdown";
import {
  Check,
  CircleAlert,
  CircleSlash,
  Copy,
  FilePen,
  FileCode2,
  FileSearch,
  ListChecks,
  Loader2,
  Pencil,
  Sparkles,
  Terminal,
  Wrench,
} from "lucide-react";
import type { AgentMessage, AgentPart } from "@/lib/agent-state";
import { elementKey, formatElementContext } from "@/lib/element";
import { isSubagentPart } from "@/lib/subagent";
import { patchLines, toolChanges } from "@/lib/tool-changes";
import { BrandMark } from "@/components/BrandMark";
import { AgentSubtask } from "@/components/AgentSubtask";
import { Button } from "@/components/ui/button";
import { Bubble, BubbleContent } from "@/components/ui/bubble";
import {
  Message,
  MessageContent,
  MessageFooter,
  MessageHeader,
} from "@/components/ui/message";
import {
  Trace,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceIcon,
  TraceLine,
  TraceTitle,
  TraceDescription,
} from "@/components/ui/trace";
import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockLine,
  CodeBlockTitle,
} from "@/components/ui/code-block";

function printable(value: unknown): string {
  if (typeof value === "string") return value;
  if (value == null) return "";
  return JSON.stringify(value, null, 2);
}

export function OutputBlock({
  value,
  title,
  diff = false,
}: {
  value: string;
  title?: string;
  diff?: boolean;
}) {
  const visible =
    value.length > 32000
      ? `${value.slice(0, 32000)}\n… Output shortened in this view`
      : value;
  return (
    <CodeBlock size="sm" className="my-2">
      <CodeBlockHeader>
        <CodeBlockTitle>{title ?? "Output"}</CodeBlockTitle>
        <CodeBlockActions>
          <CodeBlockCopyButton value={value} />
        </CodeBlockActions>
      </CodeBlockHeader>
      <CodeBlockContent className="max-h-80" lineNumbers={!diff}>
        {diff
          ? patchLines(visible)
              .filter(
                (line) => line.kind !== "header" || /^@@\s/.test(line.text),
              )
              .map((line, index) => {
                return (
                  <CodeBlockLine
                    key={index}
                    variant={
                      line.kind === "added"
                        ? "added"
                        : line.kind === "removed"
                          ? "removed"
                          : "default"
                    }
                    className={
                      line.kind === "header"
                        ? "text-muted-foreground"
                        : undefined
                    }
                  >
                    {line.text}
                  </CodeBlockLine>
                );
              })
          : visible}
      </CodeBlockContent>
    </CodeBlock>
  );
}

function MarkdownCode({ className, children }: React.ComponentProps<"code">) {
  const source = String(children ?? "").replace(/\n$/, "");
  if (className?.startsWith("language-") || source.includes("\n"))
    return (
      <OutputBlock
        value={source}
        title={className?.replace("language-", "") ?? "Code"}
      />
    );
  return (
    <code className="rounded bg-muted px-1 py-0.5 font-mono text-xs">
      {children}
    </code>
  );
}
const markdownComponents = {
  pre: ({ children }: React.ComponentProps<"pre">) => <>{children}</>,
  code: MarkdownCode,
  img: ({ alt }: React.ComponentProps<"img">) => (
    <span className="text-muted-foreground">
      [Image: {alt ?? "attachment"}]
    </span>
  ),
};

function toolVerb(tool: string, busy: boolean): string {
  const name = tool.toLowerCase();
  if (name === "bash" || name === "shell") return busy ? "Running" : "Ran";
  if (/edit|patch/.test(name)) return busy ? "Editing" : "Edited";
  if (/write/.test(name)) return busy ? "Writing" : "Wrote";
  if (/read/.test(name)) return busy ? "Reading" : "Read";
  if (/grep|glob|search|list/.test(name)) return busy ? "Searching" : "Searched";
  if (/fetch|web/.test(name)) return busy ? "Fetching" : "Fetched";
  if (/todo/.test(name)) return busy ? "Planning" : "Updated the plan";
  return tool;
}

function looksLikeCode(value: string): boolean {
  return /[/\\.]/.test(value) && !/\s{2,}/.test(value) && value.length < 160;
}

function ToolPart({ part }: { part: AgentPart }) {
  const [expanded, setExpanded] = useState(false);
  const state = part.state ?? {};
  const status = state.status ?? "pending";
  const busy =
    status === "running" || status === "pending" || status === "streaming";
  const failed = status === "error";
  const tool = part.tool ?? "tool";
  const changes = toolChanges(part);
  const input = state.input ?? {};
  const file = printable(input.filePath ?? input.path ?? input.file);
  const title =
    state.title ||
    (tool === "bash" || tool === "shell"
      ? printable(input.command)
      : file ||
        (changes.length > 1
          ? `${changes.length} files changed`
          : changes[0]?.file) ||
        tool);
  const icon =
    tool === "bash" || tool === "shell"
      ? Terminal
      : /edit|write|patch/.test(tool)
        ? FilePen
        : /read/.test(tool)
          ? FileCode2
          : /glob|grep|search|list/.test(tool)
            ? FileSearch
            : /todo/.test(tool)
              ? ListChecks
              : Wrench;
  const stopped = status === "cancelled";
  const Icon = busy ? Loader2 : failed ? CircleAlert : stopped ? CircleSlash : icon;
  const verb = toolVerb(tool, busy);
  const subject = title && title !== tool ? title : "";
  const additions = changes.reduce(
    (total, change) => total + change.additions,
    0,
  );
  const deletions = changes.reduce(
    (total, change) => total + change.deletions,
    0,
  );
  const output = printable(state.error ?? state.output);
  return (
    <TraceCollapsible open={expanded} onOpenChange={setExpanded}>
      <TraceCollapsibleTrigger
        className="studio-tool"
        aria-label={`${verb} ${subject}${failed ? ", failed" : stopped ? ", stopped" : busy ? ", in progress" : ""}`}
      >
        <TraceLine status={failed ? "error" : busy ? "running" : undefined}>
          <TraceIcon>
            <Icon className={busy ? "animate-spin studio-tool-busy" : undefined} />
          </TraceIcon>
          <TraceTitle>
            <span className="studio-tool-verb">{verb}</span>
            {subject && (
              <span className={looksLikeCode(subject) ? "studio-tool-subject is-code" : "studio-tool-subject"}>
                {subject}
              </span>
            )}
          </TraceTitle>
          {changes.length > 0 && (
            <TraceDescription
              className="studio-diffstat"
              aria-label={`${additions} lines added, ${deletions} lines removed`}
            >
              <span className="is-add">+{additions}</span>
              <span className="is-del">−{deletions}</span>
            </TraceDescription>
          )}
          {changes.length > 1 && (
            <TraceDescription className="studio-count" aria-label={`${changes.length} files`}>
              {changes.length}
            </TraceDescription>
          )}
          {(failed || stopped) && (
            <TraceDescription className={failed ? "studio-tool-state is-error" : "studio-tool-state"}>
              {failed ? "Failed" : "Stopped"}
            </TraceDescription>
          )}
        </TraceLine>
      </TraceCollapsibleTrigger>
      <TraceCollapsibleContent>
        {changes.map((change, index) => (
          <OutputBlock
            key={`${change.file}:${index}`}
            value={change.patch}
            title={change.file}
            diff
          />
        ))}
        {output && (changes.length === 0 || failed) && (
          <OutputBlock
            value={output}
            title={
              failed
                ? "Error"
                : tool === "bash" || tool === "shell"
                  ? "Terminal"
                  : "Result"
            }
          />
        )}
        {!output && changes.length === 0 && (
          <p className="studio-tool-empty">
            {busy ? "Still running…" : "No output to show."}
          </p>
        )}
        {Object.keys(input).length > 0 && (
          <TraceCollapsible>
            <TraceCollapsibleTrigger aria-label={`${tool} technical details`}>
              <TraceLine>
                <TraceTitle className="studio-tool-details">
                  Tool input
                </TraceTitle>
              </TraceLine>
            </TraceCollapsibleTrigger>
            <TraceCollapsibleContent>
              <OutputBlock value={printable(input)} title={`${tool} · input`} />
              {changes.length > 0 && output && !failed && (
                <OutputBlock value={output} title="Result" />
              )}
            </TraceCollapsibleContent>
          </TraceCollapsible>
        )}
      </TraceCollapsibleContent>
    </TraceCollapsible>
  );
}

function PartView({
  part,
  onOpenSubagent,
}: {
  part: AgentPart;
  onOpenSubagent?: (part: AgentPart) => void;
}) {
  if (isSubagentPart(part))
    return <AgentSubtask part={part} onOpen={onOpenSubagent} />;
  if (part.type === "text")
    return (
      <Streamdown
        skipHtml
        components={markdownComponents}
        className="agent-markdown"
      >
        {part.text ?? ""}
      </Streamdown>
    );
  if (part.type === "reasoning")
    return (
      <TraceCollapsible>
        <TraceCollapsibleTrigger className="studio-tool">
          <TraceLine>
            <TraceIcon>
              <Sparkles />
            </TraceIcon>
            <TraceTitle>
              <span className="studio-tool-verb">Thought it through</span>
            </TraceTitle>
          </TraceLine>
        </TraceCollapsibleTrigger>
        <TraceCollapsibleContent>
          <div className="studio-reasoning">{part.text || "Thinking…"}</div>
        </TraceCollapsibleContent>
      </TraceCollapsible>
    );
  if (part.type === "tool") return <ToolPart part={part} />;
  if (part.type === "file")
    return (
      <span className="sy-chip studio-file-chip">
        <FileCode2 aria-hidden />
        {part.filename ?? "Attached file"}
      </span>
    );
  if (part.type === "patch")
    return (
      <TraceLine>
        <TraceIcon>
          <FilePen />
        </TraceIcon>
        <TraceTitle><span className="studio-tool-verb">Updated files</span></TraceTitle>
        <TraceDescription>
          {Array.isArray(part.files) ? part.files.join(", ") : ""}
        </TraceDescription>
      </TraceLine>
    );
  return null;
}

export const AgentTurn = memo(function AgentTurn({
  message,
  onEdit,
  onOpenSubagent,
}: {
  message: AgentMessage;
  onEdit?: (text: string) => void;
  onOpenSubagent?: (part: AgentPart) => void;
}) {
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState("");
  const source = message.parts
    .filter((part) => part.type === "text")
    .map((part) => part.text ?? "")
    .join("\n");
  const user = message.role === "user";
  const system = message.role === "system";
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(source);
      setCopied(true);
      setCopyError("");
    } catch {
      setCopyError("Clipboard unavailable");
    }
  };
  return (
    <Message align={user ? "end" : "start"} className={user ? "studio-turn is-user" : system ? "studio-turn is-system" : "studio-turn"}>
      <MessageContent>
        {(system || message.demo) && (
          <MessageHeader className="studio-turn-head">
            <span className="studio-turn-who">
              {system ? (
                <CircleAlert aria-hidden className="studio-turn-alert" />
              ) : (
                <span className="agent-avatar" aria-label="Shipyard agent"><BrandMark size={13} /></span>
              )}
              {system ? "The agent hit a problem" : "Shipyard agent"}
            </span>
            {message.demo && (
              <span className="sy-chip" data-tone="warn">Simulated</span>
            )}
          </MessageHeader>
        )}
        {user ? (
          <div className="flex flex-col items-end gap-2">
            {message.attachments?.length ? (
              <div
                className="flex flex-wrap justify-end gap-1"
                aria-label="Attachments for this message"
              >
                {message.attachments.map((file, index) => (
                  <span
                    key={`${file.name}:${index}`}
                    title={file.mime}
                    className="sy-chip studio-file-chip"
                  >
                    <FileCode2 aria-hidden />
                    <span className="truncate">{file.name}</span>
                  </span>
                ))}
              </div>
            ) : null}
            {message.selectedElements?.length ? (
              <div
                className="flex flex-wrap justify-end gap-1"
                aria-label="Selected elements for this message"
              >
                {message.selectedElements.map((element, index) => (
                  <span
                    key={elementKey(element)}
                    title={element.text}
                    className="sy-chip studio-element-chip"
                  >
                    <span className="studio-element-index">{index + 1}</span>
                    <span className="truncate">{formatElementContext(element)}</span>
                  </span>
                ))}
              </div>
            ) : null}
            <Bubble align="end" variant="muted" className="studio-user-bubble">
              <BubbleContent className="whitespace-pre-wrap">
                {source}
              </BubbleContent>
            </Bubble>
          </div>
        ) : (
          <Trace className={system ? "studio-trace is-system" : "studio-trace"}>
            {message.parts.map((part) => (
              <PartView
                part={part}
                key={part.id}
                onOpenSubagent={onOpenSubagent}
              />
            ))}
          </Trace>
        )}
        {source && (
          <MessageFooter className="studio-turn-foot">
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={copied ? "Copied message" : "Copy message"}
              onClick={() => void copy()}
            >
              {copied ? <Check /> : <Copy />}
            </Button>
            {user && onEdit && (
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label="Edit as new prompt"
                onClick={() => onEdit(source)}
              >
                <Pencil />
              </Button>
            )}
            {message.model && !user && (
              <span className="studio-turn-model">{message.model}</span>
            )}
            {copyError && <span role="status">{copyError}</span>}
          </MessageFooter>
        )}
        {message.interrupted && (
          <p className="studio-turn-stopped">Stopped before finishing</p>
        )}
      </MessageContent>
    </Message>
  );
});
