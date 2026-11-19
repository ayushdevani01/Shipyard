"use client";

import dynamic from "next/dynamic";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { javascript } from "@codemirror/lang-javascript";
import { css } from "@codemirror/lang-css";
import { html } from "@codemirror/lang-html";
import { json } from "@codemirror/lang-json";
import { oneDark } from "@codemirror/theme-one-dark";
import { ChevronDown, ChevronRight, File, FileCode2, FilePlus2, Folder, FolderOpen, PanelLeft, Loader2, Paperclip, PencilLine, RefreshCw, Save, Search, Trash2, X } from "lucide-react";
import { WorkspaceEntry, WorkspaceFile, workspaceApi } from "@/lib/workspace-api";
import { WorkspaceTools } from "@/components/WorkspaceTools";
import "./code-workspace.css";

const CodeMirror = dynamic(() => import("@uiw/react-codemirror"), { ssr: false, loading: () => <div className="studio-loading" role="status"><span className="sy-dot" data-tone="brand" data-pulse="true" aria-hidden />Loading the editor…</div> });

interface OpenFile extends WorkspaceFile {
  savedContent: string;
}

interface CodeWorkspaceProps {
  projectId: string;
  enabled: boolean;
  onAttachFile?: (path: string) => void;
  refreshKey?: string | number;
  visible?: boolean;
  openPath?: string;
  slug: string;
  onPreviewStart?: () => Promise<void>;
  onPreviewStop?: () => void;
}

function fileExtensions(path: string) {
  const extension = path.split(".").pop()?.toLowerCase();
  if (["js", "jsx", "ts", "tsx", "mjs", "cjs"].includes(extension ?? "")) return [javascript({ jsx: true, typescript: extension === "ts" || extension === "tsx" })];
  if (extension === "css") return [css()];
  if (extension === "json") return [json()];
  if (extension === "html") return [html()];
  return [];
}

export function CodeWorkspace({ projectId, enabled, onAttachFile, refreshKey, visible: isVisible = true, openPath, slug, onPreviewStart, onPreviewStop }: CodeWorkspaceProps) {
  const [entries, setEntries] = useState<WorkspaceEntry[]>([]);
  const [tabs, setTabs] = useState<OpenFile[]>([]);
  const [explorerOpen, setExplorerOpen] = useState(false);
  const [activePath, setActivePath] = useState("");
  const [expanded, setExpanded] = useState<Set<string>>(new Set(["app", "src", "components", "lib"]));
  const [filter, setFilter] = useState("");
  const [loading, setLoading] = useState(false);
  const [opening, setOpening] = useState("");
  const [saving, setSaving] = useState(false);
  const [mutating, setMutating] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [reloadKey, setReloadKey] = useState(0);
  const generation = useRef(0);
  const openRequest = useRef(0);
  const tabsRef = useRef(tabs);
  tabsRef.current = tabs;
  const active = tabs.find((tab) => tab.path === activePath);
  const dirty = active ? active.content !== active.savedContent : false;
  const extensions = useMemo(() => fileExtensions(activePath), [activePath]);
  const hasUnsaved = tabs.some((tab) => tab.content !== tab.savedContent);

  useEffect(() => {
    generation.current += 1;
    setTabs([]);
    setActivePath("");
    setEntries([]);
    setError("");
    setNotice("");
    setOpening("");
    setSaving(false);
    setMutating(false);
    setRestoring(false);
  }, [projectId]);

  useEffect(() => {
    if (!enabled || !isVisible) return;
    const controller = new AbortController();
    setLoading(true);
    void workspaceApi.list(projectId, controller.signal).then((result) => {
      if (controller.signal.aborted) return;
      setEntries(result.entries);
      setNotice(result.truncated ? "Showing the first 3,000 entries. Dependencies and secrets are hidden." : "");
    }).catch((cause: unknown) => {
      if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : "Unable to load project files");
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false);
    });
    return () => controller.abort();
  }, [projectId, enabled, isVisible, refreshKey, reloadKey]);

  useEffect(() => {
    if (!enabled || !isVisible) return;
    const controller = new AbortController();
    const unchanged = tabsRef.current.filter((tab) => tab.content === tab.savedContent);
    void Promise.all(unchanged.map(async (tab) => {
      try {
        const file = await workspaceApi.read(projectId, tab.path, controller.signal);
        if (controller.signal.aborted) return;
        setTabs((previous) => previous.map((current) => current.path === tab.path && current.revision === tab.revision && current.content === current.savedContent ? { ...file, savedContent: file.content } : current));
      } catch {
        // A removed file stays open so its current contents are recoverable.
      }
    }));
    return () => controller.abort();
  }, [projectId, enabled, isVisible, refreshKey, reloadKey]);

  useEffect(() => {
    if (!hasUnsaved) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [hasUnsaved]);

  const openFile = useCallback(async (path: string, reload = false) => {
    const current = tabsRef.current.find((tab) => tab.path === path);
    if (current && !reload) { setActivePath(path); setExplorerOpen(false); return; }
    if (reload && current && current.content !== current.savedContent && !window.confirm("Discard your unsaved changes and reload this file?")) return;
    const version = generation.current;
    const request = ++openRequest.current;
    setOpening(path);
    setError("");
    try {
      const file = await workspaceApi.read(projectId, path);
      if (version !== generation.current) return;
      setTabs((previous) => {
        const next = { ...file, savedContent: file.content };
        return previous.some((tab) => tab.path === path) ? previous.map((tab) => tab.path === path ? next : tab) : [...previous, next];
      });
      if (request === openRequest.current) {
        setActivePath(path);
        setExplorerOpen(false);
      }
    } catch (cause) {
      if (version === generation.current) setError(cause instanceof Error ? cause.message : "Unable to open file");
    } finally {
      if (version === generation.current && request === openRequest.current) setOpening("");
    }
  }, [projectId]);

  useEffect(() => {
    if (enabled && isVisible && openPath) void openFile(openPath);
  }, [enabled, isVisible, openPath, openFile]);

  const saveFile = useCallback(async () => {
    if (!active || !dirty || saving || restoring) return;
    const snapshot = { ...active };
    const version = generation.current;
    setSaving(true);
    setError("");
    try {
      const file = await workspaceApi.write(projectId, snapshot);
      if (version !== generation.current) return;
      setTabs((previous) => previous.map((tab) => tab.path === file.path ? { ...tab, revision: file.revision, savedContent: snapshot.content } : tab));
      setNotice("Saved to the project workspace. The preview will update automatically.");
    } catch (cause) {
      if (version === generation.current) setError(cause instanceof Error ? cause.message : "Unable to save file");
    } finally {
      if (version === generation.current) setSaving(false);
    }
  }, [active, dirty, saving, restoring, projectId]);

  useEffect(() => {
    if (!isVisible) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
        event.preventDefault();
        void saveFile();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [saveFile, isVisible]);

  function closeFile(path: string) {
    const file = tabs.find((tab) => tab.path === path);
    if (file && file.content !== file.savedContent && !window.confirm(`Discard unsaved changes to ${path}?`)) return;
    const remaining = tabs.filter((tab) => tab.path !== path);
    setTabs(remaining);
    if (activePath === path) setActivePath(remaining.at(-1)?.path ?? "");
  }

  const visible = entries.filter((entry) => {
    if (filter) return entry.path.toLowerCase().includes(filter.toLowerCase());
    const parts = entry.path.split("/");
    return parts.slice(0, -1).every((_, index) => expanded.has(parts.slice(0, index + 1).join("/")));
  });

  async function changeFile(action: "create" | "rename" | "delete") {
    if (mutating || saving || restoring || (action !== "create" && (!active || dirty))) return;
    const name = action === "create"
      ? window.prompt("New file path (for example, src/notes.md)")
      : action === "rename" ? window.prompt("New file name", active?.path.split("/").at(-1)) : "";
    if (action !== "delete" && !name?.trim()) return;
    if (action === "delete" && !window.confirm(`Delete ${active?.path}?`)) return;
    const version = generation.current;
    setMutating(true);
    setError("");
    try {
      const result = await workspaceApi.action(projectId, action, {
        path: action === "create" ? name?.trim() : active?.path,
        name: action === "rename" ? name?.trim() : undefined,
        revision: action === "create" ? undefined : active?.revision,
      });
      if (version !== generation.current) return;
      if (action !== "create") {
        setTabs((previous) => previous.filter((file) => file.path !== active?.path));
        setActivePath("");
      }
      if (action !== "delete") {
        const parts = result.path.split("/");
        setExpanded((previous) => new Set([...previous, ...parts.slice(0, -1).map((_, i) => parts.slice(0, i + 1).join("/"))]));
        await openFile(result.path);
      }
      setReloadKey((key) => key + 1);
    } catch (cause) {
      if (version === generation.current) setError(cause instanceof Error ? cause.message : "File action failed");
    } finally {
      if (version === generation.current) setMutating(false);
    }
  }

  const tools = <WorkspaceTools projectId={projectId} slug={slug} enabled={enabled} hasUnsaved={hasUnsaved || saving || mutating} refreshKey={refreshKey}
    onPreviewStart={onPreviewStart} onPreviewStop={onPreviewStop} onRestoring={setRestoring} onRestored={() => {
      generation.current += 1;
      openRequest.current += 1;
      setTabs([]);
      setActivePath("");
      setOpening("");
      setReloadKey((key) => key + 1);
    }} />;
  if (!enabled) return <div className="code-workspace-editor">{tools}<div className="code-workspace-empty"><div className="code-workspace-empty-icon"><FileCode2 aria-hidden /></div><h3>Files appear once the workspace starts</h3><p>The studio is still booting this project. The file tree loads as soon as it’s ready.</p></div></div>;

  const lines = active ? active.content.split("\n").length : 0;
  return (
    <div className="code-workspace" data-explorer-open={explorerOpen}>
      <div className="code-mobile-controls">
        <button type="button" aria-expanded={explorerOpen} aria-controls="studio-files"
          onClick={() => setExplorerOpen(!explorerOpen)}><PanelLeft aria-hidden />Files</button>
        <span>{activePath || slug}</span>
      </div>
      <aside id="studio-files" className="code-workspace-explorer" aria-label="Project file explorer">
        <div className="code-workspace-explorer-heading">
          <span>Files</span>
          <div>
            <button type="button" className="studio-icon-button" title="New file" aria-label="New file" disabled={mutating || saving || restoring} onClick={() => void changeFile("create")}><FilePlus2 aria-hidden /></button>
            <button type="button" className="studio-icon-button" title="Refresh files" aria-label="Refresh project files" disabled={loading} onClick={() => { setError(""); setReloadKey((key) => key + 1); }}>{loading ? <Loader2 className="animate-spin" aria-hidden /> : <RefreshCw aria-hidden />}</button>
          </div>
        </div>
        <label className="code-workspace-search"><Search aria-hidden /><input aria-label="Find a project file" placeholder="Find a file" value={filter} onChange={(event) => setFilter(event.target.value)} /></label>
        <div className="code-workspace-tree">
          {visible.map((entry) => {
            const directory = entry.kind === "directory";
            const isOpen = expanded.has(entry.path);
            const depth = filter ? 0 : entry.path.split("/").length - 1;
            return <button key={entry.path} type="button" className={`code-workspace-tree-entry${activePath === entry.path ? " is-active" : ""}${directory ? " is-dir" : ""}`} style={{ paddingLeft: 8 + depth * 14 }} title={entry.path} aria-current={activePath === entry.path ? "page" : undefined} aria-expanded={directory ? isOpen : undefined} onClick={() => {
              if (!directory) { void openFile(entry.path); return; }
              setExpanded((previous) => { const next = new Set(previous); if (next.has(entry.path)) next.delete(entry.path); else next.add(entry.path); return next; });
            }}>{directory ? <>{isOpen ? <ChevronDown aria-hidden className="tree-caret" /> : <ChevronRight aria-hidden className="tree-caret" />}{isOpen ? <FolderOpen aria-hidden /> : <Folder aria-hidden />}</> : <><span className="code-workspace-tree-spacer" /><File aria-hidden /></>}<span>{filter ? entry.path : entry.path.split("/").at(-1)}</span>{opening === entry.path ? <Loader2 className="animate-spin tree-busy" aria-hidden /> : null}</button>;
          })}
          {!loading && visible.length === 0 ? <p className="code-workspace-tree-empty">{filter ? `No files match “${filter}”.` : "No source files yet."}</p> : null}
        </div>
        <div className="code-workspace-explorer-footer">Dependencies and secrets are hidden</div>
      </aside>

      <section className="code-workspace-editor" aria-label="Code editor">
        {tools}
        <div className="code-workspace-tabs" role="tablist" aria-label="Open files">
          {tabs.map((tab) => <div className={`code-workspace-tab${tab.path === activePath ? " is-active" : ""}`} key={tab.path}><button id={`file-tab-${encodeURIComponent(tab.path)}`} role="tab" aria-selected={tab.path === activePath} aria-controls="workspace-editor-panel" title={tab.path} onClick={() => { openRequest.current += 1; setActivePath(tab.path); }}><span>{tab.path.split("/").at(-1)}</span>{tab.content !== tab.savedContent ? <span className="code-workspace-dirty" aria-label="Unsaved changes" /> : null}</button><button type="button" className="code-workspace-close" aria-label={`Close ${tab.path}`} onClick={() => closeFile(tab.path)}><X aria-hidden /></button></div>)}
        </div>
        {error ? <div className="code-workspace-alert" role="alert"><span className="sy-dot" data-tone="danger" aria-hidden /><span>{error}</span>{active ? <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" onClick={() => void openFile(active.path, true)}>Reload file</button> : null}<button type="button" className="studio-icon-button" aria-label="Dismiss error" onClick={() => setError("")}><X aria-hidden /></button></div> : null}
        {active ? <>
          <div className="code-workspace-file-toolbar">
            <span className="code-workspace-breadcrumb">{active.path.split("/").map((part, index, all) => <span key={index} className={index === all.length - 1 ? "is-file" : undefined}>{part}</span>)}</span>
            <div>
              {onAttachFile ? <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => onAttachFile(active.path)}><Paperclip aria-hidden /><span className="studio-tool-label">Add to chat</span></button> : null}
              <button type="button" className="studio-icon-button" disabled={dirty || saving || mutating || restoring} aria-label={`Rename ${active.path}`} title="Rename file" onClick={() => void changeFile("rename")}><PencilLine aria-hidden /></button>
              <button type="button" className="studio-icon-button" disabled={dirty || saving || mutating || restoring} aria-label={`Delete ${active.path}`} title="Delete file" onClick={() => void changeFile("delete")}><Trash2 aria-hidden /></button>
              <button type="button" className="studio-icon-button" aria-label="Reload active file" title="Reload file from workspace" onClick={() => void openFile(active.path, true)}><RefreshCw aria-hidden /></button>
              <button type="button" className={`sy-btn sy-btn--sm ${dirty ? "sy-btn--primary" : "sy-btn--secondary"}`} disabled={!dirty || saving} onClick={() => void saveFile()}>{saving ? <Loader2 className="animate-spin" aria-hidden /> : <Save aria-hidden />}{saving ? "Saving…" : dirty ? "Save" : "Saved"}</button>
            </div>
          </div>
          <div className="code-workspace-document" id="workspace-editor-panel" role="tabpanel" aria-labelledby={`file-tab-${encodeURIComponent(active.path)}`}><CodeMirror key={active.path} value={active.content} height="100%" editable={!restoring} theme={oneDark} extensions={extensions} basicSetup={{ lineNumbers: true, foldGutter: true, highlightActiveLine: true }} onChange={(content) => setTabs((previous) => previous.map((tab) => tab.path === active.path ? { ...tab, content } : tab))} aria-label={`Edit ${active.path}`} /></div>
          <div className="code-workspace-status"><span>{lines} {lines === 1 ? "line" : "lines"}</span><span>UTF-8</span><span className="code-workspace-status-end">{dirty ? <span className="code-workspace-unsaved"><span className="sy-dot" data-tone="warn" aria-hidden />Unsaved</span> : "Saved"}<span className="code-workspace-shortcut"><kbd className="sy-kbd">Ctrl</kbd><kbd className="sy-kbd">S</kbd></span></span></div>
        </> : <div className="code-workspace-empty"><div className="code-workspace-empty-icon"><FileCode2 aria-hidden /></div><h3>Open a file to edit it</h3><p>Pick a file from the tree. You can save it here, or add it to the chat so the agent works on it.</p></div>}
        {notice ? <div className="code-workspace-notice" role="status">{notice}</div> : null}
      </section>
    </div>
  );
}
