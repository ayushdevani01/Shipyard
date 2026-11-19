"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowUpRight, Check, CloudUpload, Copy, GitBranch, Loader2, RefreshCw, RotateCcw, X } from "lucide-react";
import { websiteApi, type WebsiteStatus } from "@/lib/website-api";
import { WebsiteRepository } from "./WebsiteRepository";
import { clearWebsiteOperation } from "@/lib/website-operation";
import "./dialog.css";
import "./website-publish.css";

type Props = {
  projectId: string;
  onClose: () => void;
  onGitHub: () => void;
  onChanged: (url: string) => void;
};

export function WebsitePublishDialog({ projectId, onClose, onGitHub, onChanged }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const output = useRef<HTMLPreElement>(null);
  const [state, setState] = useState<WebsiteStatus>();
  const [selectedId, setSelectedId] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [loadError, setLoadError] = useState("");
  const [notice, setNotice] = useState("");
  const [confirmUnpublish, setConfirmUnpublish] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const [repositoryId, setRepositoryId] = useState("");
  const requestId = useRef(0);
  const mounted = useRef(false);
  const acting = useRef(false);
  const changed = useRef(onChanged);
  changed.current = onChanged;
  const activeId = useRef<string | undefined>(undefined);
  const selected = state?.versions.find((version) => version.id === selectedId) ?? state?.versions[0];
  const building = state?.versions.some((version) => version.status === "queued" || version.status === "building");
  const displayedError = error || loadError;
  const launchpad = state?.provider === "launchpad";

  function apply(next: WebsiteStatus) {
    setState(next);
    if (next.operation && next.operation.phase !== "capturing") clearWebsiteOperation(projectId, next.operation.operationId);
    if (next.available && activeId.current !== next.activeId && next.reason !== "LaunchPad status is temporarily unavailable.") {
      activeId.current = next.activeId;
      changed.current(next.activeId ? next.url : "");
    }
  }

  useEffect(() => {
    mounted.current = true;
    dialog.current?.showModal();
    return () => {
      mounted.current = false;
      requestId.current += 1;
      dialog.current?.close();
    };
  }, []);

  useEffect(() => {
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      if (!acting.current) {
        const current = ++requestId.current;
        try {
          const next = await websiteApi.status(projectId);
          if (!disposed && current === requestId.current) { apply(next); setLoadError(""); }
        } catch (cause) {
          if (!disposed && current === requestId.current) setLoadError(cause instanceof Error ? cause.message : "Could not load deployments.");
        }
      }
      if (!disposed) timer = setTimeout(poll, 2000);
    }
    void poll();
    return () => { disposed = true; clearTimeout(timer); };
  }, [projectId, refresh]);

  useEffect(() => {
    if (output.current) output.current.scrollTop = output.current.scrollHeight;
  }, [selected?.log, selected?.id]);

  async function perform(label: string, action: () => Promise<WebsiteStatus>) {
    if (acting.current) return;
    acting.current = true;
    requestId.current += 1;
    setBusy(label);
    setError("");
    setNotice("");
    try {
      const next = await action();
      if (mounted.current) { apply(next); setConfirmUnpublish(false); }
    } catch (cause) {
      if (mounted.current) setError(cause instanceof Error ? cause.message : "Publishing action failed.");
    } finally {
      acting.current = false;
      if (mounted.current) setBusy("");
    }
  }

  return (
    <dialog ref={dialog} className="dlg publish-dialog" aria-labelledby="publish-title" aria-describedby="publish-desc"
      onCancel={(event) => { event.preventDefault(); if (!busy) onClose(); }}>
      <header className="dlg-head">
        <span className="dlg-icon"><CloudUpload size={16} strokeWidth={1.75} /></span>
        <div><h2 id="publish-title" className="dlg-title">Publish website</h2><p id="publish-desc" className="dlg-desc">A public website from your saved source, with its own deployment history.</p></div>
        <button type="button" className="dlg-close" aria-label="Close publishing" disabled={!!busy} onClick={onClose}><X size={16} /></button>
      </header>
      <div className="dlg-body">
        {state && (
          <div className="publish-address">
            <span className="sy-chip" data-tone={state.activeId ? "ok" : "idle"}><span className="sy-dot" data-tone={state.activeId ? "ok" : "idle"} />{state.activeId ? "Live" : "Unpublished"}</span>
            <span className="publish-url sy-mono">{state.url || "Website publishing unavailable"}</span>
            {state.activeId && <>
              <button type="button" className="sy-btn sy-btn--ghost sy-btn--icon" aria-label="Copy website URL" onClick={() => {
                void navigator.clipboard.writeText(state.url).then(() => setNotice("Website URL copied.")).catch(() => setError("Could not copy the URL. You can select it above."));
              }}><Copy size={14} /></button>
              <a href={state.url} target="_blank" rel="noreferrer" className="sy-btn sy-btn--secondary sy-btn--sm">Visit<ArrowUpRight size={13} /></a>
            </>}
          </div>
        )}
        {!state && !displayedError && <p className="dlg-status" role="status"><Loader2 size={14} className="animate-spin" />Loading deployments…</p>}
        {state?.reason && <p className="dlg-note">{state.reason}</p>}
        {launchpad && state.available && !state.repositoryId && <WebsiteRepository projectId={projectId} value={repositoryId} onChange={setRepositoryId} onSetup={onGitHub} container={dialog} disabled={!!busy || !!building} />}
        {launchpad && state.repositoryId && <p className="dlg-note">Private GitHub repository connected. Updates publish from <span className="sy-mono">{state.branch}</span>.</p>}
        {state?.available && state.supported && <p className="dlg-note">Save editor changes before publishing. The build uses a source snapshot. Your live website stays available while you edit or stop the workspace.</p>}
        {notice && <p className="publish-notice" role="status"><Check size={13} />{notice}</p>}
        {displayedError && <p className="dlg-alert" role="alert">{displayedError}<button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!!busy} onClick={() => { setError(""); setRefresh((value) => value + 1); }}>Refresh status</button></p>}
        {state && <section aria-label="Deployment history" className="publish-history">
          <div className="publish-section-head"><h3>Deployments</h3><button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" aria-label="Refresh deployments" disabled={!!busy} onClick={() => setRefresh((value) => value + 1)}><RefreshCw size={13} /></button></div>
          {state.versions.length === 0 ? <p className="publish-empty">No deployments yet. Publish a version to make this project available at its public address.</p> : <>
            <div className="publish-versions" role="group" aria-label="Choose a deployment">
              {state.versions.map((version, index) => <button type="button" key={version.id} className="publish-version" aria-pressed={selected?.id === version.id} onClick={() => setSelectedId(version.id)}>
                <span className="sy-dot" data-tone={version.id === state.activeId ? "ok" : version.status === "failed" ? "danger" : version.status === "ready" ? "idle" : "brand"} />
                <span>Version {state.versions.length - index}<time dateTime={version.createdAt}>{new Date(version.createdAt).toLocaleString()}</time></span>
                <span className="publish-version-status">{version.id === state.activeId ? "Live" : version.status === "ready" ? "Ready" : version.status === "failed" ? "Failed" : version.status === "queued" ? "Queued" : "Building"}</span>
              </button>)}
            </div>
            {selected && <div className="publish-build-output">
              <div className="publish-section-head"><h3>Build logs</h3>{!launchpad && selected.status === "ready" && selected.id !== state.activeId && <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" disabled={!!busy || building} onClick={() => void perform("Switching version…", () => websiteApi.activate(projectId, selected.id))}><RotateCcw size={13} />{state.activeId ? "Roll back to this version" : "Publish this version"}</button>}
              {launchpad && selected.status === "failed" && selected.id === state.operation?.deploymentId && state.operation.phase === "failed" && <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" disabled={!!busy || building || !state.available} onClick={() => void perform("Retrying build…", () => websiteApi.retry(projectId, selected.id, state.repositoryId || 0))}><RotateCcw size={13} />Retry this commit</button>}</div>
              {selected.error && <p className="dlg-alert" role="alert">{selected.error}</p>}
              <pre ref={output} tabIndex={0} aria-label="Build logs">{selected.log || "Waiting for build output…"}</pre>
            </div>}
          </>}
        </section>}
        {confirmUnpublish && <div className="publish-confirm" role="alert"><p>Unpublish this website? Its public address will return a not-found page. Saved versions remain available to publish again.</p><div><button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!!busy} onClick={() => setConfirmUnpublish(false)}>Keep website live</button><button type="button" className="sy-btn sy-btn--danger sy-btn--sm" disabled={!!busy} onClick={() => void perform("Unpublishing…", () => websiteApi.unpublish(projectId))}>Confirm unpublish</button></div></div>}
      </div>
      <footer className="dlg-foot">
        <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm dlg-foot-left" disabled={!!busy} onClick={onGitHub}><GitBranch size={14} />Publish source to GitHub</button>
        {state?.activeId && !launchpad && <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!!busy || building} onClick={() => setConfirmUnpublish(true)}>Unpublish</button>}
        <button type="button" className="sy-btn sy-btn--primary" disabled={!state?.available || !state.supported || !!busy || building || (launchpad && !state.repositoryId && !repositoryId)} onClick={() => {
          setSelectedId("");
          void perform("Starting build…", () => launchpad ? websiteApi.launchpadPublish(projectId, state?.repositoryId || Number(repositoryId)) : websiteApi.publish(projectId));
        }}>{(busy || building) && <Loader2 size={14} className="animate-spin" />}{busy || (building ? "Building…" : state?.activeId ? "Publish update" : "Publish website")}</button>
      </footer>
    </dialog>
  );
}
