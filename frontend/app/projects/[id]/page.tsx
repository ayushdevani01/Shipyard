"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import {
  Code2,
  Eye,
  PanelBottom,
  Settings2,
  Circle,
  GitBranch,
  Rocket,
} from "lucide-react";
import dynamic from "next/dynamic";
import { AppShell } from "@/components/AppShell";
import { ChatPanel } from "@/components/ChatPanel";
import { GitHubRepositoryDialog } from "@/components/GitHubRepositoryDialog";
import { SubagentChat } from "@/components/SubagentChat";
import { ElementPickerBanner } from "@/components/ElementPickerBanner";
import { ErrorToast, useErrorToast } from "@/components/ErrorToast";
import { LogPanel } from "@/components/LogPanel";
import { PreviewFrame } from "@/components/PreviewFrame";
import {
  RateLimitToast,
  useRateLimitHandler,
} from "@/components/RateLimitToast";
import { SettingsPanel } from "@/components/SettingsPanel";
import { useAuth } from "@/components/AuthProvider";
import { api, wsSessionUrl } from "@/lib/api";
import {
  ApiError,
  type AgentProvider,
  type ElementContext,
  type Project,
  type StreamEvent,
} from "@/lib/types";
import { SessionWebSocket, appendStreamEvent } from "@/lib/ws";
import { getAgentOptions, syncAgentSession } from "@/lib/agent-api";
import {
  initialAgentState,
  reduceAgentEvent,
  type AgentPart,
} from "@/lib/agent-state";
import {
  addElementSelection,
  elementKey,
  MAX_SELECTED_ELEMENTS,
} from "@/lib/element";
import type { AgentOptions, PromptRequest, Session } from "@/lib/types";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle,
} from "@/components/ui/resizable";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

const CodeWorkspace = dynamic(
  () =>
    import("@/components/CodeWorkspace").then((module) => module.CodeWorkspace),
  {
    ssr: false,
    loading: () => (
      <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
        Loading editor…
      </div>
    ),
  },
);

export default function ProjectPage() {
  const params = useParams<{ id: string }>();
  const projectId = params.id;
  const { token, ready, disconnect } = useAuth();
  const router = useRouter();
  const [githubOpen, setGithubOpen] = useState(false);
  useEffect(() => {
    const query = new URLSearchParams(window.location.search);
    if (query.has("github_connected") || query.has("github_error"))
      setGithubOpen(true);
  }, []);
  const { rateLimitError, dismissRateLimit, handleError } =
    useRateLimitHandler();
  const { errorMessage, showError, dismissError } = useErrorToast();

  const [project, setProject] = useState<Project | null>(null);
  const [sessionId, setSessionId] = useState<string | null>(null);
  const [chats, setChats] = useState<Session[]>([]);
  const [chatBusy, setChatBusy] = useState(false);
  const [subagent, setSubagent] = useState<AgentPart>();
  const [events, setEvents] = useState<StreamEvent[]>([]);
  const [agentState, setAgentState] = useState(initialAgentState);
  const [agentOptions, setAgentOptions] = useState<AgentOptions>();
  const [attachedFiles, setAttachedFiles] = useState<string[]>([]);
  const [activeView, setActiveView] = useState("preview");
  const [editorOpened, setEditorOpened] = useState(false);
  const [openFile, setOpenFile] = useState<string>();
  const [compact, setCompact] = useState(false);
  const [fileVersion, setFileVersion] = useState(0);
  const [wsStatus, setWsStatus] = useState("connecting");
  const [selectedElements, setSelectedElements] = useState<ElementContext[]>(
    [],
  );
  const [sending, setSending] = useState(false);
  const [running, setRunning] = useState(false);
  const [aborting, setAborting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [initStatus, setInitStatus] = useState<string | null>(
    "Loading project…",
  );
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [previewUrl, setPreviewUrl] = useState<string>();
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewError, setPreviewError] = useState<string>();
  const [activityOpen, setActivityOpen] = useState(false);
  const previewRequest = useRef(0);

  useEffect(() => {
    setSelectedElements([]);
  }, [projectId]);

  useEffect(() => {
    const query = window.matchMedia("(max-width: 850px)");
    const update = () => setCompact(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    if (!sessionId) return;
    let cancelled = false;
    setAgentOptions(undefined);
    getAgentOptions(projectId, sessionId)
      .then((options) => {
        if (!cancelled) setAgentOptions(options);
      })
      .catch(() => {
        if (!cancelled)
          setAgentOptions({
            models: [],
            agents: [],
            commands: [],
            capabilities: {},
            available: false,
            reason:
              "Could not load OpenCode models. Reopen the project to retry.",
          });
      });
    return () => {
      cancelled = true;
    };
  }, [projectId, sessionId]);

  const loadPreview = useCallback(async () => {
    const requestId = ++previewRequest.current;
    setPreviewLoading(true);
    setPreviewError(undefined);
    setPreviewUrl(undefined);
    try {
      const result = await api.startPreview(projectId);
      if (requestId === previewRequest.current) setPreviewUrl(result.url);
    } catch (err) {
      if (requestId === previewRequest.current)
        setPreviewError(
          err instanceof Error ? err.message : "Preview unavailable",
        );
    } finally {
      if (requestId === previewRequest.current) setPreviewLoading(false);
    }
  }, [projectId]);

  const wsRef = useRef<SessionWebSocket | null>(null);
  const elementRef = useRef<ElementContext[]>([]);
  elementRef.current = selectedElements;

  useEffect(() => {
    if (ready && !token) router.replace("/");
  }, [ready, token, router]);

  const initProject = useCallback(async () => {
    setError(null);
    setInitStatus("Loading project…");
    try {
      const p = await api.getProject(projectId);
      setProject(p);

      setInitStatus("Starting workspace…");
      const started = await api.startProject(projectId);
      setProject(started);

      setInitStatus("Loading conversation…");
      const session = await api.ensureSession(projectId);
      const result = await api.listSessions(projectId);
      setChats(result.sessions);
      let selected = session.id;
      try {
        const saved = localStorage.getItem(`shipyard:chat:${projectId}`);
        if (result.sessions.some((chat) => chat.id === saved))
          selected = saved!;
      } catch {
        /* Storage is optional. */
      }
      setSessionId(selected);
      setInitStatus(null);
      void loadPreview();
    } catch (err) {
      setInitStatus(null);
      if (
        err instanceof ApiError &&
        (err.status === 401 || err.status === 403)
      ) {
        disconnect();
        router.replace(
          `/?auth_error=${encodeURIComponent(
            "Your session expired. Continue with GitHub to sign in again.",
          )}`,
        );
        return;
      }
      if (!handleError(err)) {
        const detail = err instanceof Error ? err.message : "Unknown error";
        showError(`Failed to start project: ${detail}`);
        setError(detail);
      }
    }
  }, [projectId, handleError, showError, disconnect, router, loadPreview]);

  useEffect(() => {
    if (token) void initProject();
  }, [token, initProject]);

  useEffect(() => {
    if (!sessionId || !token) return;

    setEvents([]);
    setAgentState(initialAgentState);
    setRunning(false);
    setAborting(false);

    let disposed = false;
    let syncing = false;
    const reconcile = async () => {
      if (disposed || syncing) return;
      syncing = true;
      try {
        const snapshots = await syncAgentSession(projectId, sessionId);
        if (!disposed) {
          setAgentState((previous) =>
            snapshots.reduce(reduceAgentEvent, previous),
          );
          const status = (
            snapshots.at(-1)?.payload as {
              event?: { properties?: { status?: string } };
            }
          )?.event?.properties?.status;
          if (status) setRunning(status === "running");
        }
      } catch (error) {
        if (!disposed)
          console.warn(
            "Native session reconciliation unavailable",
            error instanceof Error ? error.message : "unknown error",
          );
      } finally {
        syncing = false;
      }
    };
    const ws = new SessionWebSocket(
      wsSessionUrl(sessionId),
      (event) => {
        setEvents((prev) => appendStreamEvent(prev, event));
        setAgentState((previous) => reduceAgentEvent(previous, event));
        if (event.type === "session_state") {
          const payload = event.payload as {
            state?: string;
            preview_url?: string;
          } | null;
          const state = payload?.state;
          if (state === "running") {
            setRunning(true);
            setAborting(false);
          } else if (
            state === "done" ||
            state === "error" ||
            state === "idle"
          ) {
            setRunning(false);
            setAborting(false);
            setFileVersion((previous) => previous + 1);
          }
        } else if (event.type === "error") {
          // Terminal error frames can arrive without a follow-up session_state.
          setRunning(false);
          setAborting(false);
        }
      },
      (status) => {
        setWsStatus(status);
        if (status === "open") void reconcile();
      },
    );
    ws.connect();
    wsRef.current = ws;

    return () => {
      disposed = true;
      ws.disconnect();
      wsRef.current = null;
    };
  }, [projectId, sessionId, token]);

  const handleClearLogs = useCallback(() => {
    setEvents((previous) =>
      previous.filter((event) =>
        [
          "user_message",
          "agent_message",
          "agent_thinking",
          "agent_event",
          "error",
        ].includes(event.type),
      ),
    );
  }, []);

  const handleReconnectWs = useCallback(() => {
    if (!sessionId) return;
    wsRef.current?.reconnect(wsSessionUrl(sessionId));
  }, [sessionId]);

  const handleSend = async (
    message: string,
    provider: AgentProvider,
    options?: Omit<PromptRequest, "text" | "provider" | "element" | "elements">,
  ) => {
    if (!sessionId || running) return;
    setSending(true);
    try {
      const elements = elementRef.current;
      await api.sendPrompt(projectId, sessionId, {
        text: message,
        provider,
        ...options,
        elements: elements.length ? elements : undefined,
      });
      // Optimistic: keep Abort available until session_state arrives.
      setRunning(true);
      const submitted = new Set(elements.map(elementKey));
      setSelectedElements((previous) =>
        previous.filter((item) => !submitted.has(elementKey(item))),
      );
      setAttachedFiles([]);
    } catch (err) {
      setRunning(false);
      if (!handleError(err)) {
        const detail = err instanceof Error ? err.message : "Unknown error";
        showError(`Prompt failed: ${detail}`);
      }
      throw err;
    } finally {
      setSending(false);
    }
  };

  const handleAbort = async () => {
    if (!sessionId || aborting) return;
    setAborting(true);
    try {
      await api.abortSession(sessionId);
    } catch (err) {
      setAborting(false);
      if (!handleError(err)) {
        const detail = err instanceof Error ? err.message : "Unknown error";
        showError(`Abort failed: ${detail}`);
      }
    }
  };

  const selectChat = (id: string) => {
    if (running || sending || chatBusy || !chats.some((chat) => chat.id === id))
      return;
    setSubagent(undefined);
    setSelectedElements([]);
    setAttachedFiles([]);
    setSessionId(id);
    try {
      localStorage.setItem(`shipyard:chat:${projectId}`, id);
    } catch {
      /* Storage is optional. */
    }
  };
  const createChat = async () => {
    if (running || sending || chatBusy) return;
    setChatBusy(true);
    try {
      const chat = await api.createSession(projectId);
      setChats((previous) => [...previous, chat]);
      setSubagent(undefined);
      setSelectedElements([]);
      setAttachedFiles([]);
      setSessionId(chat.id);
      try {
        localStorage.setItem(`shipyard:chat:${projectId}`, chat.id);
      } catch {
        /* Storage is optional. */
      }
    } catch (cause) {
      showError(
        cause instanceof Error ? cause.message : "Could not create chat.",
      );
    } finally {
      setChatBusy(false);
    }
  };

  if (!ready || !token) {
    return <div className="loading-screen">Loading…</div>;
  }

  return (
    <AppShell
      workspace
      title={project?.name ?? "Project"}
      actions={
        <>
          <Button
            type="button"
            variant="ghost"
            size="xs"
            aria-pressed={activityOpen}
            onClick={() => setActivityOpen(!activityOpen)}
          >
            <PanelBottom /> Activity
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="xs"
            onClick={() => setSettingsOpen(true)}
          >
            <Settings2 /> <span className="hidden sm:inline">Settings</span>
          </Button>
          <Tooltip>
            <TooltipTrigger
              render={
                <Button variant="outline" size="xs" aria-disabled="true" />
              }
            >
              <Rocket /> Publish
            </TooltipTrigger>
            <TooltipContent>
              LaunchPad deployment integration is coming later.
            </TooltipContent>
          </Tooltip>
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() => setGithubOpen(true)}
          >
            <GitBranch /> GitHub
          </Button>
        </>
      }
    >
      {githubOpen && (
        <GitHubRepositoryDialog
          purpose="publish"
          projectId={projectId}
          onClose={() => setGithubOpen(false)}
        />
      )}
      {error && (
        <div className="error-banner">
          {error}{" "}
          <button
            type="button"
            className="btn-ghost btn-sm"
            onClick={() => void initProject()}
          >
            Retry workspace
          </button>
        </div>
      )}

      <div className="project-workspace">
        {initStatus && !sessionId && (
          <div className="seed-status-banner" role="status">
            <div className="seed-status-indicator" aria-hidden />
            <div className="seed-status-copy">
              <strong>{initStatus}</strong>
              <span>
                {initStatus === "Starting workspace…"
                  ? "Seeding template and preparing the dev environment."
                  : "Setting up your workspace before chat is available."}
              </span>
            </div>
          </div>
        )}

        <ElementPickerBanner
          previewUrl={previewUrl}
          selections={selectedElements}
          onSelect={(element) => {
            if (
              elementRef.current.length >= MAX_SELECTED_ELEMENTS &&
              !elementRef.current.some(
                (item) => elementKey(item) === elementKey(element),
              )
            ) {
              showError(
                `Select up to ${MAX_SELECTED_ELEMENTS} elements per message. Remove one to add another.`,
              );
              return;
            }
            setSelectedElements((previous) =>
              addElementSelection(previous, element),
            );
          }}
          onClear={() => setSelectedElements([])}
        />

        <ResizablePanelGroup
          orientation={compact ? "vertical" : "horizontal"}
          className="workspace-panels"
        >
          <ResizablePanel
            id="chat"
            defaultSize={compact ? "48%" : "34%"}
            minSize={compact ? "200px" : "320px"}
          >
            <ChatPanel
              key={sessionId}
              sessionId={sessionId ?? undefined}
              chats={chats}
              onSelectChat={selectChat}
              onCreateChat={() => void createChat()}
              chatBusy={chatBusy}
              onOpenSubagent={setSubagent}
              events={events}
              onSend={handleSend}
              onAbort={handleAbort}
              selectedElements={selectedElements}
              disabled={!sessionId}
              sending={sending}
              running={running}
              aborting={aborting}
              state={agentState}
              options={agentOptions}
              projectId={projectId}
              attachedFiles={attachedFiles}
              onRemoveFile={(path) =>
                setAttachedFiles((previous) =>
                  previous.filter((item) => item !== path),
                )
              }
              onBrowseFiles={() => {
                setEditorOpened(true);
                setActiveView("code");
              }}
              onOpenFile={(path) => {
                setOpenFile(path);
                setEditorOpened(true);
                setActiveView("code");
              }}
              onRemoveElement={(key) =>
                setSelectedElements((previous) =>
                  previous.filter((item) => elementKey(item) !== key),
                )
              }
            />
          </ResizablePanel>
          {subagent && sessionId ? (
            <>
              <ResizableHandle />
              <ResizablePanel id="subagent" defaultSize="30%" minSize="280px">
                <SubagentChat
                  key={`${sessionId}:${subagent.id}`}
                  projectID={projectId}
                  chatID={sessionId}
                  part={subagent}
                  onClose={() => setSubagent(undefined)}
                  onOpenSubagent={setSubagent}
                />
              </ResizablePanel>
            </>
          ) : null}
          <ResizableHandle />
          <ResizablePanel
            id="workbench"
            defaultSize={compact ? "52%" : "66%"}
            minSize="200px"
          >
            <div className="workbench">
              <div className="workbench-header">
                <Tabs
                  value={activeView}
                  onValueChange={(value) => {
                    setActiveView(String(value));
                    if (value === "code") setEditorOpened(true);
                  }}
                >
                  <TabsList variant="line">
                    <TabsTrigger value="preview">
                      <Eye />
                      Preview
                    </TabsTrigger>
                    <TabsTrigger value="code">
                      <Code2 />
                      Code
                    </TabsTrigger>
                  </TabsList>
                </Tabs>
                <Badge variant="outline" className="gap-1 text-[9px]">
                  <GitBranch className="size-3" />
                  {project?.githubBranch || "Workspace"}
                </Badge>
              </div>
              <div className="workbench-body" hidden={activeView !== "preview"}>
                <PreviewFrame
                  url={previewUrl}
                  loading={previewLoading || Boolean(initStatus)}
                  error={previewError}
                  onReload={() => void loadPreview()}
                  selectedCount={selectedElements.length}
                />
              </div>
              {editorOpened && (
                <div className="workbench-body" hidden={activeView !== "code"}>
                  <CodeWorkspace
                    projectId={projectId}
                    slug={project?.slug ?? "project"}
                    onPreviewStart={loadPreview}
                    onPreviewStop={() => {
                      previewRequest.current += 1;
                      setPreviewUrl(undefined);
                      setPreviewLoading(false);
                      setPreviewError("Preview stopped.");
                    }}
                    enabled={Boolean(sessionId)}
                    visible={activeView === "code"}
                    openPath={openFile}
                    refreshKey={fileVersion}
                    onAttachFile={(path) =>
                      setAttachedFiles((previous) =>
                        previous.includes(path)
                          ? previous
                          : [...previous, path].slice(-5),
                      )
                    }
                  />
                </div>
              )}
              {activityOpen && (
                <div className="workspace-activity">
                  <LogPanel
                    events={events}
                    wsStatus={wsStatus}
                    onClear={handleClearLogs}
                    onReconnect={handleReconnectWs}
                  />
                </div>
              )}
            </div>
          </ResizablePanel>
        </ResizablePanelGroup>
        <footer className="workspace-statusbar">
          <span className="flex items-center gap-1.5">
            <Circle
              className={`size-1.5 fill-current ${wsStatus === "open" ? "text-emerald-400" : "text-amber-400"}`}
            />
            {wsStatus === "open" ? "Connected" : wsStatus}{" "}
            <span className="ml-2 opacity-60">
              {running ? "Thinking…" : "Ready"}
            </span>
          </span>
          <span>
            {project?.template.startsWith("react-") ? "React + Vite" : "Next.js"} <span className="mx-2 opacity-30">/</span> Project workspace
          </span>
        </footer>
      </div>

      <SettingsPanel
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        onError={(err) => {
          if (!handleError(err)) {
            setError(err instanceof Error ? err.message : "Settings error");
          }
        }}
      />

      <ErrorToast message={errorMessage} onDismiss={dismissError} />
      <RateLimitToast error={rateLimitError} onDismiss={dismissRateLimit} />
    </AppShell>
  );
}
