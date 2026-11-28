"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import {
  Code2,
  Eye,
  PanelBottom,
  Settings2,
  GitBranch,
  ArrowUpRight,
  MessageSquare,
  Bot,
} from "lucide-react";
import dynamic from "next/dynamic";
import { AppShell } from "@/components/AppShell";
import { ChatPanel } from "@/components/ChatPanel";
import { GitHubRepositoryDialog } from "@/components/GitHubRepositoryDialog";
import { WebsitePublishDialog } from "@/components/WebsitePublishDialog";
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
import { api } from "@/lib/api";
import {
  ApiError,
  type AgentProvider,
  type ElementContext,
  type Project,
  type StreamEvent,
} from "@/lib/types";
import { appendStreamEvent } from "@/lib/ws";
import { watchSessionEvents } from "@/lib/session-feed";
import { getAgentOptions } from "@/lib/agent-api";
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
import { clearFirstPrompt, peekFirstPrompt } from "@/lib/prompt-handoff";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle,
} from "@/components/ui/resizable";

const CodeWorkspace = dynamic(
  () =>
    import("@/components/CodeWorkspace").then((module) => module.CodeWorkspace),
  {
    ssr: false,
    loading: () => (
      <div className="studio-loading" role="status">
        <span className="sy-dot" data-tone="brand" data-pulse="true" aria-hidden />
        Loading the editor…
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
  const [publishOpen, setPublishOpen] = useState(false);
  useEffect(() => {
    const query = new URLSearchParams(window.location.search);
    if (query.has("website_publish")) setPublishOpen(true);
    else if (query.has("github_connected") || query.has("github_error")) setGithubOpen(true);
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
  const [mobilePane, setMobilePane] = useState<"chat" | "workbench" | "subagent">("chat");
  const [fileVersion, setFileVersion] = useState(0);
  const [streamStatus, setStreamStatus] = useState("connecting");
  const [historyReady, setHistoryReady] = useState(false);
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
  const [modelOptionsVersion, setModelOptionsVersion] = useState(0);
  const [retryAvailable, setRetryAvailable] = useState(false);
  const lastPrompt = useRef<{ sessionId: string; request: PromptRequest } | undefined>(undefined);
  const [previewUrl, setPreviewUrl] = useState<string>();
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewError, setPreviewError] = useState<string>();
  const [activityOpen, setActivityOpen] = useState(false);
  const previewRequest = useRef(0);
  // A prompt queued by the create flow; read without consuming so StrictMode re-renders keep it.
  const [firstPrompt, setFirstPrompt] = useState<string | null>(null);
  useEffect(() => {
    setFirstPrompt(peekFirstPrompt(projectId));
  }, [projectId]);
  const firstPromptSent = useCallback(() => {
    clearFirstPrompt(projectId);
    setFirstPrompt(null);
  }, [projectId]);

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
  }, [projectId, sessionId, modelOptionsVersion]);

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

  const feedRef = useRef<ReturnType<typeof watchSessionEvents> | null>(null);
  const submitting = useRef(false);
  const elementRef = useRef<ElementContext[]>([]);
  elementRef.current = selectedElements;

  useEffect(() => {
    if (ready && !token) router.replace("/login");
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
          `/login?auth_error=${encodeURIComponent(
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
    setHistoryReady(false);
    setRunning(false);
    setAborting(false);
    setRetryAvailable(false);

    let ready = false;
    let wasRunning = false;
    let lastState: string | undefined;
    let terminal: "done" | "error" | undefined;
    const feed = watchSessionEvents(
      (after, signal) => api.sessionEvents(sessionId, after, signal),
      (page, caughtUp) => {
        if (page.events.length) {
          setEvents((previous) => page.events.reduce(appendStreamEvent, previous));
          setAgentState((previous) => page.events.reduce(reduceAgentEvent, previous));
        }
        for (const event of page.events) {
          if (event.type === "user_message") {
            lastState = "running";
            terminal = undefined;
          } else if (event.type === "session_state") {
            const state = (event.payload as { state?: string } | null)?.state;
            if (!state) continue;
            lastState = state;
            if (state === "done" || state === "error") terminal = state;
          } else if (event.type === "error") {
            lastState = terminal = "error";
          }
        }
        if (!caughtUp || submitting.current) return;

        // During a rolling release, older APIs only return history.
        const active = page.running ?? lastState === "running";
        setRunning(active);
        if (!active) {
          setAborting(false);
          if (ready && (terminal || wasRunning)) {
            setRetryAvailable(terminal === "error");
            setFileVersion((previous) => previous + 1);
            if (terminal === "done" || (!terminal && wasRunning)) void loadPreview();
          }
          terminal = undefined;
        }
        wasRunning = active;
        if (!ready) {
          ready = true;
          setHistoryReady(true);
        }
      },
      setStreamStatus,
    );
    feedRef.current = feed;
    const resume = () => {
      if (document.visibilityState === "visible") feed.refresh();
    };
    window.addEventListener("online", resume);
    document.addEventListener("visibilitychange", resume);
    return () => {
      window.removeEventListener("online", resume);
      document.removeEventListener("visibilitychange", resume);
      feed.close();
      feedRef.current = null;
    };
  }, [projectId, sessionId, token, loadPreview]);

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

  const refreshActivity = useCallback(() => {
    feedRef.current?.refresh();
  }, []);

  const submitPrompt = async (request: PromptRequest) => {
    if (!sessionId || !historyReady || running || submitting.current) return;
    submitting.current = true;
    setSending(true);
    setRetryAvailable(false);
    setRunning(true);
    try {
      await api.sendPrompt(projectId, sessionId, request);
      lastPrompt.current = { sessionId, request };
    } catch (err) {
      setRunning(false);
      if (!handleError(err)) {
        const detail = err instanceof Error ? err.message : "Unknown error";
        showError(`Prompt failed: ${detail}`);
      }
      throw err;
    } finally {
      submitting.current = false;
      setSending(false);
      refreshActivity();
    }
  };

  const handleSend = async (
    message: string,
    provider: AgentProvider,
    options?: Omit<PromptRequest, "text" | "provider" | "element" | "elements">,
  ) => {
    const elements = elementRef.current;
    await submitPrompt({ text: message, provider, ...options, elements: elements.length ? elements : undefined });
    const submitted = new Set(elements.map(elementKey));
    setSelectedElements((previous) => previous.filter((item) => !submitted.has(elementKey(item))));
    setAttachedFiles([]);
  };

  const retryPrompt = async (model: string) => {
    const previous = lastPrompt.current;
    if (!previous || previous.sessionId !== sessionId) return;
    try {
      await submitPrompt({ ...previous.request, model, variant: undefined });
    } catch {
      setRetryAvailable(true);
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
    } finally {
      refreshActivity();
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

  function showFile(path?: string) {
    if (path) setOpenFile(path);
    setEditorOpened(true);
    setActiveView("code");
    setMobilePane("workbench");
  }

  function showSubagent(part: AgentPart) {
    setSubagent(part);
    setMobilePane("subagent");
  }

  if (!ready || !token) {
    return <div className="loading-screen">Opening the studio…</div>;
  }

  const stackLabel = project
    ? project.template.startsWith("react-")
      ? "React + Vite"
      : project.template.startsWith("web-animated-")
        ? "HTML + Vite"
        : project.template === "nextjs-postgres"
          ? "Next.js + Postgres"
          : project.template
    : "";
  const connected = streamStatus === "open";
  const agentLabel = running
    ? "Agent working"
    : sessionId
      ? "Agent ready"
      : "Agent offline";

  return (
    <AppShell
      workspace
      title={project?.name ?? "Project"}
      actions={
        <>
          <button
            type="button"
            className="sy-btn sy-btn--ghost sy-btn--sm studio-top-action"
            aria-label="Activity log"
            title="Activity log"
            aria-pressed={activityOpen}
            onClick={() => {
              setActivityOpen(!activityOpen);
              if (!activityOpen) setMobilePane("workbench");
            }}
          >
            <PanelBottom aria-hidden />
            <span className="studio-action-label">Activity</span>
          </button>
          <button
            type="button"
            className="sy-btn sy-btn--ghost sy-btn--sm studio-top-action"
            aria-label="Model connections"
            title="Model connections"
            onClick={() => setSettingsOpen(true)}
          >
            <Settings2 aria-hidden />
            <span className="studio-action-label">Models</span>
          </button>
          <button
            type="button"
            className="sy-btn sy-btn--primary sy-btn--sm studio-publish"
            aria-label="Publish website"
            onClick={() => setPublishOpen(true)}
          >
            Publish
            <ArrowUpRight aria-hidden />
          </button>
        </>
      }
    >
      {publishOpen && (
        <WebsitePublishDialog
          projectId={projectId}
          onClose={() => setPublishOpen(false)}
          onGitHub={() => { setPublishOpen(false); setGithubOpen(true); }}
          onChanged={(url) => setProject((current) => current ? { ...current, deployUrl: url } : current)}
        />
      )}
      {githubOpen && (
        <GitHubRepositoryDialog
          purpose="publish"
          projectId={projectId}
          onClose={() => setGithubOpen(false)}
        />
      )}

      <div className="project-workspace" data-mobile-pane={mobilePane}>
        {error && (
          <div className="studio-alert" role="alert">
            <span className="sy-dot" data-tone="danger" aria-hidden />
            <span className="studio-alert-text">{error}</span>
            <button
              type="button"
              className="sy-btn sy-btn--secondary sy-btn--sm"
              onClick={() => void initProject()}
            >
              Retry workspace
            </button>
          </div>
        )}
        {initStatus && !sessionId && (
          <div className="studio-progress" role="status">
            <span className="studio-progress-bar" aria-hidden />
            <span className="sy-dot" data-tone="brand" data-pulse="true" aria-hidden />
            <strong>{initStatus}</strong>
            <span>
              {initStatus === "Starting workspace…"
                ? "Copying the starter and booting its dev server. This usually takes under a minute."
                : initStatus === "Loading conversation…"
                  ? "Reconnecting to the agent and your chat history."
                  : "Fetching project details."}
            </span>
          </div>
        )}

        <nav className="studio-mobile-nav" aria-label="Studio panels">
          <button type="button" aria-pressed={mobilePane === "chat"} onClick={() => setMobilePane("chat")}>
            <MessageSquare aria-hidden />Chat
          </button>
          <button type="button" aria-pressed={mobilePane === "workbench" && activeView === "preview"} onClick={() => { setActiveView("preview"); setMobilePane("workbench"); }}>
            <Eye aria-hidden />Preview
          </button>
          <button type="button" aria-pressed={mobilePane === "workbench" && activeView === "code"} onClick={() => showFile()}>
            <Code2 aria-hidden />Code
          </button>
          {subagent && (
            <button type="button" aria-pressed={mobilePane === "subagent"} onClick={() => setMobilePane("subagent")}>
              <Bot aria-hidden />Subagent
            </button>
          )}
        </nav>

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

        <ResizablePanelGroup orientation="horizontal" className="workspace-panels">
          <ResizablePanel
            id="chat"
            className="studio-chat-pane"
            defaultSize="34%"
            minSize={compact ? "0px" : "320px"}
          >
            <ChatPanel
              key={sessionId}
              sessionId={sessionId ?? undefined}
              chats={chats}
              onSelectChat={selectChat}
              onCreateChat={() => void createChat()}
              chatBusy={chatBusy}
              onOpenSubagent={showSubagent}
              events={events}
              onSend={handleSend}
              onConnectModel={() => setSettingsOpen(true)}
              onRetry={retryAvailable && lastPrompt.current?.sessionId === sessionId ? retryPrompt : undefined}
              onAbort={handleAbort}
              selectedElements={selectedElements}
              disabled={!sessionId || !historyReady}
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
              onBrowseFiles={() => showFile()}
              onOpenFile={showFile}
              onRemoveElement={(key) =>
                setSelectedElements((previous) =>
                  previous.filter((item) => elementKey(item) !== key),
                )
              }
              initialPrompt={firstPrompt ?? undefined}
              onInitialPromptSent={firstPromptSent}
            />
          </ResizablePanel>
          {subagent && sessionId ? (
            <>
              <ResizableHandle className="studio-handle" />
              <ResizablePanel id="subagent" className="studio-subagent-pane" defaultSize="30%" minSize={compact ? "0px" : "260px"}>
                <SubagentChat
                  key={`${sessionId}:${subagent.id}`}
                  projectID={projectId}
                  chatID={sessionId}
                  part={subagent}
                  onClose={() => { setSubagent(undefined); setMobilePane("chat"); }}
                  onOpenSubagent={showSubagent}
                />
              </ResizablePanel>
            </>
          ) : null}
          <ResizableHandle className="studio-handle" />
          <ResizablePanel
            id="workbench"
            className="studio-workbench-pane"
            defaultSize="66%"
            minSize={compact ? "0px" : "240px"}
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
                  <TabsList className="studio-segmented" aria-label="Workbench view">
                    <TabsTrigger value="preview">
                      <Eye aria-hidden />
                      Preview
                    </TabsTrigger>
                    <TabsTrigger value="code">
                      <Code2 aria-hidden />
                      Code
                    </TabsTrigger>
                  </TabsList>
                </Tabs>
                <span className="studio-branch" title={project?.githubBranch ? `Branch ${project.githubBranch}` : "Not connected to GitHub yet"}>
                  <GitBranch aria-hidden />
                  {project?.githubBranch || "local"}
                </span>
              </div>
              <div className="workbench-body" hidden={activeView !== "preview"}>
                <PreviewFrame
                  url={previewUrl}
                  loading={previewLoading || Boolean(initStatus)}
                  error={previewError}
                  onReload={() => void loadPreview()}
                  onOpen={async () => (await api.startPreview(projectId)).url}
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
                    visible={activeView === "code" && (!compact || mobilePane === "workbench")}
                    openPath={openFile}
                    refreshKey={fileVersion}
                    onAttachFile={(path) => {
                      setAttachedFiles((previous) =>
                        previous.includes(path) ? previous : [...previous, path].slice(-5)
                      );
                      setMobilePane("chat");
                    }}
                  />
                </div>
              )}
              {activityOpen && (
                <div className="workspace-activity">
                  <LogPanel
                    events={events}
                    streamStatus={streamStatus}
                    onClear={handleClearLogs}
                    onReconnect={refreshActivity}
                    onClose={() => setActivityOpen(false)}
                  />
                </div>
              )}
            </div>
          </ResizablePanel>
        </ResizablePanelGroup>
        <footer className="workspace-statusbar">
          <span className="studio-status-item">
            <span
              className="sy-dot"
              data-tone={connected ? "ok" : streamStatus === "error" || streamStatus === "closed" ? "danger" : "warn"}
              aria-hidden
            />
            {connected ? "Connected" : streamStatus === "connecting" ? "Connecting" : streamStatus === "reconnecting" ? "Waiting for updates" : streamStatus === "closed" ? "Disconnected" : streamStatus}
          </span>
          <span className="studio-status-item" aria-live="polite">
            {running && <span className="sy-dot" data-tone="brand" data-pulse="true" aria-hidden />}
            {agentLabel}
          </span>
          {stackLabel && <span className="studio-status-item studio-status-end">{stackLabel}</span>}
        </footer>
      </div>

      <SettingsPanel
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        onKeysChanged={() => setModelOptionsVersion((value) => value + 1)}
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
