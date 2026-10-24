"use client";

import { useEffect, useRef, useState } from "react";
import {
  ArrowUp,
  Command,
  FileCode2,
  Loader2,
  Mic,
  Paperclip,
  Plus,
  Sparkles,
  Square,
  X,
} from "lucide-react";
import type {
  AgentOptions,
  AgentProvider,
  ElementContext,
  PromptAttachment,
  PromptRequest,
  StreamEvent,
  Session,
} from "@/lib/types";
import {
  projectAgentEvents,
  type AgentState,
  type AgentPart,
} from "@/lib/agent-state";
import { ChatSessions } from "@/components/ChatSessions";
import { AgentModelControls } from "@/components/AgentModelControls";
import { useVoiceInput } from "@/lib/use-voice-input";
import { elementKey, formatElementContext } from "@/lib/element";
import { AgentTurn } from "@/components/AgentTurn";
import { AgentActivity } from "@/components/AgentActivity";
import { AgentRequests } from "@/components/AgentRequests";
import { Button } from "@/components/ui/button";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupTextarea,
} from "@/components/ui/input-group";
import {
  Attachment,
  AttachmentContent,
  AttachmentTitle,
  AttachmentActions,
  AttachmentAction,
} from "@/components/ui/attachment";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

export type { AgentProvider };
type PromptOptions = Omit<
  PromptRequest,
  "text" | "provider" | "element" | "elements"
>;
interface ChatPanelProps {
  events?: StreamEvent[];
  state?: AgentState;
  onSend: (
    message: string,
    provider: AgentProvider,
    options?: PromptOptions,
  ) => Promise<void>;
  onAbort?: () => Promise<void>;
  selectedElements: ElementContext[];
  onRemoveElement?: (key: string) => void;
  attachedFiles?: string[];
  onRemoveFile?: (path: string) => void;
  onBrowseFiles?: () => void;
  onOpenFile?: (path: string) => void;
  options?: AgentOptions;
  projectId?: string;
  disabled?: boolean;
  sending?: boolean;
  running?: boolean;
  aborting?: boolean;
  defaultProvider?: AgentProvider;
  sessionId?: string;
  chats?: Session[];
  onSelectChat?: (id: string) => void;
  onCreateChat?: () => void;
  chatBusy?: boolean;
  onOpenSubagent?: (part: AgentPart) => void;
}
const emptyFiles: string[] = [];
const suggestions = [
  {
    title: "Build a landing page",
    prompt: "Build a polished, responsive landing page for this project.",
  },
  {
    title: "Explore this project",
    prompt:
      "Explain the structure of this codebase and suggest the next useful improvements.",
  },
  {
    title: "Improve the design",
    prompt:
      "Review the current UI, then improve its typography, spacing, and responsiveness.",
  },
];

export function ChatPanel({
  events = [],
  state: projection,
  onSend,
  onAbort,
  selectedElements,
  onRemoveElement,
  attachedFiles = emptyFiles,
  onRemoveFile,
  onBrowseFiles,
  onOpenFile,
  options,
  projectId,
  disabled,
  sending,
  running,
  aborting,
  sessionId,
  chats,
  onSelectChat,
  onCreateChat,
  chatBusy,
  onOpenSubagent,
}: ChatPanelProps) {
  const [message, setMessage] = useState("");
  const [model, setModel] = useState("");
  const [variant, setVariant] = useState<string | null>(null);
  const [agent, setAgent] = useState("");
  const [uploads, setUploads] = useState<PromptAttachment[]>([]);
  const [localError, setLocalError] = useState("");
  const [uploading, setUploading] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const audioInput = useRef<HTMLInputElement>(null);
  const state = projection ?? projectAgentEvents(events);
  const selectedModel = options?.models?.find(
    (item) => item.id === (model || options.defaultModel),
  );
  const effectiveVariant =
    variant ??
    (selectedModel?.id === options?.defaultModel
      ? options?.defaultVariant
      : undefined);
  const lastModel = [...state.messages]
    .reverse()
    .find((item) => item.tokens)?.model;
  const contextLimit = options?.models?.find(
    (item) => item.id === lastModel || item.id.endsWith(`/${lastModel}`),
  )?.context;
  const busy = Boolean(
    disabled ||
      sending ||
      running ||
      aborting ||
      uploading ||
      !options ||
      options.available === false,
  );
  const voice = useVoiceInput((value) =>
    setMessage((previous) => `${previous}${previous ? " " : ""}${value}`),
  );
  const slashQuery =
    message.startsWith("/") && !message.includes(" ")
      ? message.slice(1).toLowerCase()
      : null;
  const commands =
    slashQuery !== null
      ? (options?.commands ?? [])
          .filter((command) =>
            command.name.toLowerCase().startsWith(slashQuery),
          )
          .slice(0, 8)
      : [];
  useEffect(() => {
    if (model && !options?.models?.some((item) => item.id === model)) {
      setModel("");
      setVariant("");
    }
  }, [options, model]);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (
      !message.trim() ||
      busy ||
      voice.listening ||
      voice.starting ||
      voice.processing
    )
      return;
    setLocalError("");
    const match = /^\/([\w.-]+)(?:\s+([\s\S]*))?$/.exec(message.trim());
    const command =
      match && options?.commands.some((item) => item.name === match[1])
        ? match[1]
        : undefined;
    const attachments = [
      ...attachedFiles.map((path) => ({
        path,
        mime: "text/plain",
        name: path,
      })),
      ...uploads,
    ];
    try {
      await onSend(command ? match?.[2] || "" : message.trim(), "opencode", {
        model: selectedModel?.id,
        variant: effectiveVariant || undefined,
        agent: agent || undefined,
        command,
        attachments: attachments.length ? attachments : undefined,
      });
      setMessage("");
      setUploads([]);
    } catch (error) {
      setLocalError(
        error instanceof Error
          ? error.message
          : "Could not send prompt. Your draft is still here.",
      );
    }
  };
  const attach = async (files: FileList | null) => {
    if (!files?.length) return;
    setLocalError("");
    setUploading(true);
    try {
      const entries = Array.from(files);
      if (uploads.length + attachedFiles.length + entries.length > 5)
        throw new Error("Attach up to five files per message.");
      const existingBytes = uploads.reduce(
        (total, file) => total + (file.content?.length ?? 0),
        0,
      );
      if (
        entries.reduce((total, file) => total + file.size, 0) * 1.34 +
          existingBytes >
        1024 * 1024
      )
        throw new Error("Attachments must total less than 1 MB.");
      const next = await Promise.all(
        entries.map(
          (file) =>
            new Promise<PromptAttachment>((resolve, reject) => {
              const safeImage = /^image\/(png|jpeg|webp|gif)$/.test(file.type);
              const safeText =
                /^text\//.test(file.type) ||
                /\.(txt|md|json|tsx?|jsx?|css|html|csv|ya?ml)$/.test(file.name);
              if (!safeImage && !safeText) {
                reject(
                  new Error("Use PNG, JPG, WebP, GIF, or a text/code file."),
                );
                return;
              }
              const reader = new FileReader();
              reader.onerror = () =>
                reject(new Error(`Could not read ${file.name}`));
              reader.onload = () =>
                resolve({
                  name: file.name,
                  mime: safeImage ? file.type : file.type || "text/plain",
                  content: String(reader.result),
                });
              reader.readAsDataURL(file);
            }),
        ),
      );
      setUploads((previous) => [...previous, ...next]);
    } catch (error) {
      setLocalError(
        error instanceof Error ? error.message : "Could not attach file",
      );
    } finally {
      setUploading(false);
      if (fileInput.current) fileInput.current.value = "";
    }
  };
  const edit = (value: string) => {
    setMessage(value);
    textarea.current?.focus();
  };
  return (
    <section className="agent-chat" aria-label="Coding agent chat">
      <header className="agent-chat-header">
        <div className="flex items-center gap-2">
          <Sparkles className="size-3.5" />
          <h2 className="text-xs font-medium">Agent</h2>
        </div>
        {chats && sessionId && onSelectChat && onCreateChat ? (
          <ChatSessions
            chats={chats}
            selected={sessionId}
            disabled={chatBusy || running || sending}
            onSelect={onSelectChat}
            onCreate={onCreateChat}
          />
        ) : (
          <span className="text-[10px] text-muted-foreground">
            {running ? "Thinking…" : "Project chat"}
          </span>
        )}
      </header>
      <MessageScrollerProvider autoScroll>
        <MessageScroller className="min-h-0 flex-1">
          <MessageScrollerViewport aria-label="Project conversation">
            <MessageScrollerContent className="gap-6 p-5">
              {state.messages.length === 0 ? (
                <div className="agent-empty">
                  <div className="agent-empty-mark">
                    <Sparkles className="size-6" />
                  </div>
                  <h2>What are we building?</h2>
                  <p>
                    Your idea. A working application.
                    <br />
                    Let’s make something worth shipping.
                  </p>
                  <div className="mt-7 flex w-full flex-col gap-2">
                    {suggestions.map((item) => (
                      <Button
                        key={item.title}
                        variant="outline"
                        className="justify-between text-xs"
                        onClick={() => edit(item.prompt)}
                      >
                        {item.title}
                        <ArrowUp className="size-3 rotate-45" />
                      </Button>
                    ))}
                  </div>
                </div>
              ) : (
                state.messages.map((item) => (
                  <MessageScrollerItem
                    key={item.id}
                    messageId={item.id}
                    scrollAnchor={item.role === "user"}
                  >
                    <AgentTurn
                      message={item}
                      onEdit={edit}
                      onOpenSubagent={onOpenSubagent}
                    />
                  </MessageScrollerItem>
                ))
              )}
              {running && (
                <div
                  className="flex items-center gap-2 text-xs text-muted-foreground"
                  role="status"
                >
                  <Loader2 className="size-3 animate-spin" />
                  Thinking…
                </div>
              )}
              {projectId && (
                <AgentRequests
                  projectId={projectId}
                  chatID={sessionId}
                  requests={state.requests}
                  capabilities={options?.capabilities}
                />
              )}
            </MessageScrollerContent>
          </MessageScrollerViewport>
          <MessageScrollerButton />
        </MessageScroller>
      </MessageScrollerProvider>
      <div className="agent-composer-area">
        <input
          ref={audioInput}
          type="file"
          accept="audio/*"
          className="hidden"
          aria-label="Transcribe local audio file"
          onChange={(event) => {
            const file = event.target.files?.[0];
            if (file) voice.transcribeFile(file);
            event.target.value = "";
          }}
        />
        <AgentActivity
          state={state}
          contextLimit={contextLimit}
          onOpenFile={onOpenFile}
        />
        {voice.listening || voice.starting || voice.processing ? (
          <div className="flex items-center gap-2 px-1 pb-2 text-xs text-muted-foreground">
            <p role="status" className="flex-1">
              {voice.starting
                ? "Waiting for microphone permission…"
                : voice.status}
            </p>
            <Button
              type="button"
              size="xs"
              variant="ghost"
              onClick={voice.cancel}
            >
              Cancel
            </Button>
          </div>
        ) : null}
        {(localError || voice.error) && (
          <div role="alert" className="mb-2 text-xs text-destructive">
            {localError || voice.error}
          </div>
        )}
        {options?.available === false && (
          <p role="alert" className="mb-2 text-[10px] text-muted-foreground">
            {options.reason ||
              "OpenCode is unavailable. Retry when the runtime is ready."}
          </p>
        )}
        <form ref={form} onSubmit={submit} className="relative">
          {commands.length > 0 && (
            <div
              className="slash-menu"
              role="listbox"
              aria-label="Slash commands"
            >
              {commands.map((command) => (
                <button
                  type="button"
                  key={command.name}
                  role="option"
                  aria-selected={false}
                  onClick={() => edit(`/${command.name} `)}
                >
                  <Command className="size-3" />
                  <span>
                    /{command.name}
                    <small>{command.description}</small>
                  </span>
                </button>
              ))}
            </div>
          )}
          <InputGroup className="agent-prompt-input">
            {(selectedElements.length > 0 ||
              attachedFiles.length > 0 ||
              uploads.length > 0) && (
              <InputGroupAddon
                align="block-start"
                className="flex-wrap gap-1.5"
              >
                {selectedElements.map((element, index) => (
                  <Attachment size="xs" key={elementKey(element)}>
                    <AttachmentContent>
                      <AttachmentTitle
                        title={element.text || formatElementContext(element)}
                      >
                        {index + 1}. {formatElementContext(element)}
                      </AttachmentTitle>
                    </AttachmentContent>
                    <AttachmentActions>
                      <AttachmentAction
                        aria-label={`Remove selected element ${index + 1}`}
                        onClick={() => onRemoveElement?.(elementKey(element))}
                      >
                        <X />
                      </AttachmentAction>
                    </AttachmentActions>
                  </Attachment>
                ))}
                {attachedFiles.map((path) => (
                  <Attachment size="xs" key={path}>
                    <FileCode2 className="ml-1 size-3 text-muted-foreground" />
                    <AttachmentContent>
                      <AttachmentTitle>{path}</AttachmentTitle>
                    </AttachmentContent>
                    <AttachmentActions>
                      <AttachmentAction
                        aria-label={`Remove ${path}`}
                        onClick={() => onRemoveFile?.(path)}
                      >
                        <X />
                      </AttachmentAction>
                    </AttachmentActions>
                  </Attachment>
                ))}
                {uploads.map((file, index) => (
                  <Attachment size="xs" key={`${index}-${file.name}`}>
                    <Paperclip className="ml-1 size-3 text-muted-foreground" />
                    <AttachmentContent>
                      <AttachmentTitle>{file.name}</AttachmentTitle>
                    </AttachmentContent>
                    <AttachmentActions>
                      <AttachmentAction
                        aria-label={`Remove ${file.name}`}
                        onClick={() =>
                          setUploads((previous) =>
                            previous.filter(
                              (_, position) => position !== index,
                            ),
                          )
                        }
                      >
                        <X />
                      </AttachmentAction>
                    </AttachmentActions>
                  </Attachment>
                ))}
              </InputGroupAddon>
            )}
            <InputGroupTextarea
              ref={textarea}
              aria-label="Message your coding agent"
              value={message}
              onChange={(event) => setMessage(event.target.value)}
              placeholder="Ask, build, or change anything…"
              disabled={busy}
              className="min-h-24 resize-none px-3.5 py-3 text-sm"
              onKeyDown={(event) => {
                if (
                  event.key === "Enter" &&
                  !event.shiftKey &&
                  !event.nativeEvent.isComposing
                ) {
                  event.preventDefault();
                  form.current?.requestSubmit();
                }
              }}
            />
            <InputGroupAddon
              align="block-end"
              className="flex-wrap gap-0.5 px-2 pb-2"
            >
              <DropdownMenu>
                <DropdownMenuTrigger
                  render={
                    <InputGroupButton
                      size="icon-sm"
                      variant="ghost"
                      aria-label="Add context"
                      disabled={busy || voice.processing || voice.starting}
                    />
                  }
                >
                  <Plus />
                </DropdownMenuTrigger>
                <DropdownMenuContent side="top" className="w-52">
                  <DropdownMenuItem onClick={onBrowseFiles}>
                    <FileCode2 />
                    Add project file
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    disabled={!options?.capabilities.attachments}
                    onClick={() => fileInput.current?.click()}
                  >
                    <Paperclip />
                    Upload image or text
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onClick={() => edit("/")}
                    disabled={!options?.commands?.length}
                  >
                    <Command />
                    Slash commands
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    disabled={voice.listening}
                    onClick={() => audioInput.current?.click()}
                  >
                    <Mic />
                    Transcribe audio locally
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <InputGroupButton
                      size="icon-sm"
                      variant="ghost"
                      aria-label={
                        voice.listening ? "Stop dictation" : "Dictate message"
                      }
                      disabled={busy || voice.processing || voice.starting}
                      aria-pressed={voice.listening || voice.starting}
                      onClick={() => void voice.toggle()}
                    />
                  }
                >
                  <Mic className={voice.listening ? "text-red-400" : ""} />
                </TooltipTrigger>
                <TooltipContent>
                  {voice.supported
                    ? "Record locally, then tap again to transcribe. First use downloads a speech model; audio stays on your device."
                    : "Microphone unavailable — click for help"}
                </TooltipContent>
              </Tooltip>
              <div className="ml-auto flex min-w-0 flex-1 flex-wrap items-center justify-end gap-0.5">
                <AgentModelControls
                  options={options}
                  selectedModel={selectedModel}
                  effectiveVariant={effectiveVariant}
                  agent={agent}
                  busy={busy}
                  onModelChange={setModel}
                  onVariantChange={setVariant}
                  onAgentChange={setAgent}
                />
                {running && onAbort ? (
                  <InputGroupButton
                    aria-label="Stop agent"
                    size="icon-sm"
                    variant="default"
                    disabled={aborting}
                    onClick={() => void onAbort()}
                  >
                    {aborting ? (
                      <Loader2 className="animate-spin" />
                    ) : (
                      <Square className="size-3 fill-current" />
                    )}
                  </InputGroupButton>
                ) : (
                  <InputGroupButton
                    aria-label="Send message"
                    type="submit"
                    size="icon-sm"
                    variant="default"
                    className="rounded-full"
                    disabled={
                      busy ||
                      voice.listening ||
                      voice.starting ||
                      voice.processing ||
                      !message.trim()
                    }
                  >
                    {sending || uploading ? (
                      <Loader2 className="animate-spin" />
                    ) : (
                      <ArrowUp />
                    )}
                  </InputGroupButton>
                )}
              </div>
            </InputGroupAddon>
          </InputGroup>
          <input
            type="file"
            ref={fileInput}
            hidden
            multiple
            accept="image/png,image/jpeg,image/webp,image/gif,text/*,.md,.json,.tsx,.ts,.jsx,.js,.css,.html,.csv,.yaml,.yml"
            onChange={(event) => void attach(event.target.files)}
          />
        </form>
        <div className="mt-2 flex flex-wrap justify-between gap-x-2 gap-y-1 px-1 text-[9px] text-muted-foreground">
          <span>
            {options?.demo
              ? "Local demo · no model credits used"
              : options?.freeOnly
                ? "Free models · provider limits apply"
                : "Project files · separate chat history"}
          </span>
          <span>
            ↵ Send <span className="ml-1 opacity-60">⇧↵ New line</span>
          </span>
        </div>
      </div>
    </section>
  );
}
