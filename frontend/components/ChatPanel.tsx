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
  ScanLine,
  CornerDownLeft,
  LayoutTemplate,
  FolderTree,
  SlidersHorizontal,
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
  onConnectModel?: () => void;
  onRetry?: (model: string) => Promise<void>;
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
  /** A prompt queued by the create flow: prefilled, then sent once the agent is ready. */
  initialPrompt?: string;
  onInitialPromptSent?: () => void;
}
const emptyFiles: string[] = [];
/** Survives ChatPanel remounts (it is keyed by session) so a queued prompt is sent at most once. */
const autoSentPrompts = new Set<string>();
const suggestions = [
  {
    title: "Turn the starter into a landing page",
    Icon: LayoutTemplate,
    prompt: "Build a responsive landing page for this project: a clear headline, what it does, and one call to action.",
  },
  {
    title: "Walk me through the code",
    Icon: FolderTree,
    prompt:
      "Explain how this project is structured and where I should make my first change.",
  },
  {
    title: "Tighten the typography and spacing",
    Icon: SlidersHorizontal,
    prompt:
      "Review the current UI, then improve its typography, spacing, and mobile layout without changing the content.",
  },
];

export function ChatPanel({
  events = [],
  state: projection,
  onSend,
  onConnectModel,
  onRetry,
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
  initialPrompt,
  onInitialPromptSent,
}: ChatPanelProps) {
  const [message, setMessage] = useState(initialPrompt ?? "");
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
  const needsModel = Boolean(options?.freeOnly && !selectedModel);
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

  const autoKey = initialPrompt && sessionId ? `${sessionId}\u0000${initialPrompt}` : "";
  // The page reads the queued prompt after the first render, so prefill when it arrives.
  useEffect(() => {
    if (initialPrompt && !autoSentPrompts.has(autoKey))
      setMessage((current) => current || initialPrompt);
  }, [initialPrompt, autoKey]);
  const voiceBusy = voice.listening || voice.starting || voice.processing;
  useEffect(() => {
    if (!autoKey || autoSentPrompts.has(autoKey)) return;
    if (busy || needsModel || voiceBusy) return;
    if (message.trim() !== initialPrompt?.trim()) return;
    autoSentPrompts.add(autoKey);
    form.current?.requestSubmit();
  }, [autoKey, busy, needsModel, voiceBusy, message, initialPrompt]);
  const waitingForModel = Boolean(
    initialPrompt && !autoSentPrompts.has(autoKey) && needsModel && message.trim() === initialPrompt.trim(),
  );

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (
      !message.trim() ||
      busy || needsModel ||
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
      const sent = message.trim();
      await onSend(command ? match?.[2] || "" : sent, "opencode", {
        model: selectedModel?.id,
        variant: effectiveVariant || undefined,
        agent: agent || undefined,
        command,
        attachments: attachments.length ? attachments : undefined,
      });
      setMessage("");
      setUploads([]);
      if (initialPrompt && sent === initialPrompt.trim()) onInitialPromptSent?.();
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
        <h2 className="studio-chat-title">
          <span className="sy-dot" data-tone={running ? "brand" : sessionId ? "ok" : "idle"} data-pulse={running ? "true" : undefined} aria-hidden />
          Agent
        </h2>
        {chats && sessionId && onSelectChat && onCreateChat ? (
          <ChatSessions
            chats={chats}
            selected={sessionId}
            disabled={chatBusy || running || sending}
            onSelect={onSelectChat}
            onCreate={onCreateChat}
          />
        ) : (
          <span className="studio-chat-meta">
            {running ? "Working…" : "Connecting to the agent…"}
          </span>
        )}
      </header>
      <MessageScrollerProvider autoScroll>
        <MessageScroller className="min-h-0 flex-1">
          <MessageScrollerViewport aria-label="Project conversation">
            <MessageScrollerContent className="studio-thread">
              {state.messages.length === 0 ? (
                <div className="agent-empty">
                  <h2>What should we change first?</h2>
                  <p>
                    Describe a feature or a fix in plain words. The agent edits
                    the project files and the preview reloads as it works.
                  </p>
                  <div className="agent-starters" aria-label="Suggested prompts">
                    {suggestions.map(({ title, prompt, Icon }) => (
                      <button type="button" key={title} onClick={() => edit(prompt)}>
                        <Icon aria-hidden />
                        <span>{title}</span>
                        <CornerDownLeft aria-hidden className="agent-starter-enter" />
                      </button>
                    ))}
                  </div>
                  <p className="agent-empty-tip">
                    <ScanLine aria-hidden />
                    Tip: turn on the element picker in the preview to point at the exact thing you want changed.
                  </p>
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
                <div className="studio-working" role="status">
                  <span className="sy-dot" data-tone="brand" data-pulse="true" aria-hidden />
                  {aborting ? "Stopping…" : "Working on it"}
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
          <div className="studio-composer-note">
            <span className="sy-dot" data-tone="danger" data-pulse={voice.listening ? "true" : undefined} aria-hidden />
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
          <div role="alert" className="studio-composer-note is-error">
            {localError || voice.error}
          </div>
        )}
        {options?.available === false && (
          <p role="alert" className="studio-composer-note">
            {options.reason ||
              "OpenCode is unavailable. Retry when the runtime is ready."}
          </p>
        )}
        {waitingForModel && (
          <p role="status" className="studio-composer-note is-brand">
            Your prompt is ready. Choose a model below, then press Enter to start building.
          </p>
        )}
        {onRetry && !sending && !running && (
          <div className="studio-retry" role="alert">
            <span>The last prompt failed. Pick a model and send it again.</span>
            <div>
              <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={onConnectModel}>
                Connect a model
              </button>
              <button
                type="button"
                className="sy-btn sy-btn--secondary sy-btn--sm"
                disabled={busy || !selectedModel}
                onClick={() => selectedModel && void onRetry(selectedModel.id)}
              >
                Retry with {selectedModel?.name ?? "selected model"}
              </button>
            </div>
          </div>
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
              placeholder={
                selectedElements.length
                  ? "What should change about the selected element?"
                  : "Describe a change or ask about the code…"
              }
              disabled={busy}
              className="studio-composer-input"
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
            <InputGroupAddon align="block-end" className="studio-composer-bar">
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
                  <Mic className={voice.listening ? "studio-mic-live" : ""} />
                </TooltipTrigger>
                <TooltipContent>
                  {voice.supported
                    ? "Record locally, then tap again to transcribe. First use downloads a speech model; audio stays on your device."
                    : "Microphone unavailable — click for help"}
                </TooltipContent>
              </Tooltip>
              <div className="studio-composer-controls">
                <AgentModelControls
                  options={options}
                  selectedModel={selectedModel}
                  effectiveVariant={effectiveVariant}
                  agent={agent}
                  busy={busy}
                  onModelChange={setModel}
                  onVariantChange={setVariant}
                  onAgentChange={setAgent}
                  onConnectModel={onConnectModel}
                />
                {running && onAbort ? (
                  <InputGroupButton
                    aria-label="Stop agent"
                    title="Stop the agent"
                    size="icon-sm"
                    variant="default"
                    className="studio-send is-stop"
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
                    className="studio-send"
                    disabled={
                      busy || needsModel ||
                      voice.listening ||
                      voice.starting ||
                      voice.processing ||
                      !message.trim()
                    }
                  >
                    {sending || uploading ? (
                      <Loader2 className="animate-spin" />
                    ) : (
                      <ArrowUp strokeWidth={2.4} aria-hidden />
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
        <div className="studio-composer-hints">
          <span>
            {options?.demo
              ? "Local demo, no model credits used"
              : options?.freeOnly && selectedModel?.free === false
                ? "Uses your API key. Provider charges may apply."
                : options?.freeOnly
                ? "Free models. Provider limits apply."
                : "Chats share the project files"}
          </span>
          {options?.available === false && onConnectModel && (
            <button type="button" className="studio-link" onClick={onConnectModel}>Connect a model</button>
          )}
          <span className="studio-keys" aria-label="Enter sends, Shift plus Enter adds a new line">
            <kbd className="sy-kbd">↵</kbd> send
            <kbd className="sy-kbd">⇧</kbd><kbd className="sy-kbd">↵</kbd> new line
          </span>
        </div>
      </div>
    </section>
  );
}
