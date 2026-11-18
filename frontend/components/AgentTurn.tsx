"use client";

import { memo, useState } from "react";
import { Streamdown } from "streamdown";
import {
  Brain,
  Check,
  CircleAlert,
  Copy,
  FileCode2,
  Loader2,
  Pencil,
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
import { Badge } from "@/components/ui/badge";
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

function ToolPart({ part }: { part: AgentPart }) {
  const [expanded, setExpanded] = useState<boolean>();
  const state = part.state ?? {};
  const status = state.status ?? "pending";
  const busy =
    status === "running" || status === "pending" || status === "streaming";
  const failed = status === "error";
  const tool = part.tool ?? "tool";
  const changes = toolChanges(part);
  const editing = /edit|write|patch/i.test(tool) || changes.length > 0;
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
        ? Pencil
        : /read|glob|grep/.test(tool)
          ? FileCode2
          : Wrench;
  const Icon = busy
    ? Loader2
    : failed
      ? CircleAlert
      : editing && status === "completed"
        ? Check
        : icon;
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
    <TraceCollapsible open={expanded ?? editing} onOpenChange={setExpanded}>
      <TraceCollapsibleTrigger aria-label={`${tool}: ${title}`}>
        <TraceLine status={failed ? "error" : busy ? "running" : undefined}>
          <TraceIcon>
            <Icon
              className={
                busy
                  ? "animate-spin"
                  : failed
                    ? "text-red-400"
                    : editing && status === "completed"
                      ? "text-emerald-400"
                      : ""
              }
            />
          </TraceIcon>
          <TraceTitle>{title || tool}</TraceTitle>
          {changes.length > 0 && (
            <TraceDescription
              className="flex gap-1.5 text-[11px]"
              aria-label={`${additions} lines added, ${deletions} lines removed`}
            >
              <span className="text-emerald-400">+{additions}</span>
              <span className="text-red-400">−{deletions}</span>
            </TraceDescription>
          )}
          <TraceDescription
            className={
              failed
                ? "text-red-400"
                : editing && status === "completed"
                  ? "text-emerald-400"
                  : undefined
            }
          >
            {busy
              ? status
              : failed
                ? "Failed"
                : status === "cancelled"
                  ? "Stopped"
                  : "Done"}
          </TraceDescription>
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
          <p className="text-xs">
            {busy ? "Thinking…" : "Tool completed without text output."}
          </p>
        )}
        {Object.keys(input).length > 0 && (
          <TraceCollapsible>
            <TraceCollapsibleTrigger aria-label={`${tool} technical details`}>
              <TraceLine>
                <TraceTitle className="text-[11px]">
                  Technical details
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
        className="agent-markdown text-sm leading-7"
      >
        {part.text ?? ""}
      </Streamdown>
    );
  if (part.type === "reasoning")
    return (
      <TraceCollapsible>
        <TraceCollapsibleTrigger>
          <TraceLine>
            <TraceIcon>
              <Brain />
            </TraceIcon>
            <TraceTitle>Reasoning</TraceTitle>
          </TraceLine>
        </TraceCollapsibleTrigger>
        <TraceCollapsibleContent>
          <div className="whitespace-pre-wrap text-xs leading-6">
            {part.text || "Thinking…"}
          </div>
        </TraceCollapsibleContent>
      </TraceCollapsible>
    );
  if (part.type === "tool") return <ToolPart part={part} />;
  if (part.type === "file")
    return (
      <Badge variant="outline">
        <FileCode2 className="size-3" />
        {part.filename ?? "Attached file"}
      </Badge>
    );
  if (part.type === "patch")
    return (
      <TraceLine>
        <TraceIcon>
          <Pencil />
        </TraceIcon>
        <TraceTitle>Updated files</TraceTitle>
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
    <Message align={user ? "end" : "start"}>
      <MessageContent>
        {(system || message.demo) && (
          <MessageHeader className="px-0">
            <span className="flex items-center gap-2 font-medium text-foreground">
              {system ? (
                <CircleAlert className="size-3.5 text-destructive" />
              ) : (
                <span className="agent-avatar" aria-label="Shipyard agent"><BrandMark size={15} /></span>
              )}
              {system ? "Something went wrong" : ""}
            </span>
            {message.demo && (
              <Badge variant="outline" className="ml-2 text-[9px]">
                Simulated
              </Badge>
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
                  <Badge
                    variant="outline"
                    key={`${file.name}:${index}`}
                    title={file.mime}
                    className="max-w-full gap-1 text-[10px]"
                  >
                    <FileCode2 className="size-3 shrink-0" />
                    <span className="truncate">{file.name}</span>
                  </Badge>
                ))}
              </div>
            ) : null}
            {message.selectedElements?.length ? (
              <div
                className="flex flex-wrap justify-end gap-1"
                aria-label="Selected elements for this message"
              >
                {message.selectedElements.map((element, index) => (
                  <Badge
                    variant="outline"
                    key={elementKey(element)}
                    title={element.text}
                    className="max-w-full text-[9px]"
                  >
                    <FileCode2 className="size-3 shrink-0" />
                    <span className="truncate">
                      {index + 1}. {formatElementContext(element)}
                    </span>
                  </Badge>
                ))}
              </div>
            ) : null}
            <Bubble align="end" variant="muted">
              <BubbleContent className="whitespace-pre-wrap leading-6">
                {source}
              </BubbleContent>
            </Bubble>
          </div>
        ) : (
          <Trace className={system ? "text-destructive" : ""}>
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
          <MessageFooter className="gap-1 px-0 opacity-60 transition-opacity group-hover/message:opacity-100">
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
            {message.model && (
              <span className="ml-1 text-[10px]">{message.model}</span>
            )}
            {copyError && <span role="status">{copyError}</span>}
          </MessageFooter>
        )}
        {message.interrupted && (
          <p className="mt-2 text-[10px] text-muted-foreground">Stopped</p>
        )}
      </MessageContent>
    </Message>
  );
});
