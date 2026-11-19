"use client";

import { useEffect, useState } from "react";
import { Archive, History, Play, RotateCw, Square, Terminal } from "lucide-react";
import { workspaceApi, type WorkspaceCheckpoint } from "@/lib/workspace-api";

type Props = {
  projectId: string;
  slug: string;
  enabled: boolean;
  hasUnsaved: boolean;
  refreshKey?: string | number;
  onRestored: () => void;
  onRestoring: (restoring: boolean) => void;
  onPreviewStart?: () => Promise<void>;
  onPreviewStop?: () => void;
};

export function WorkspaceTools({ projectId, slug, enabled, hasUnsaved, refreshKey, onRestored, onRestoring, onPreviewStart, onPreviewStop }: Props) {
  const [historyOpen, setHistoryOpen] = useState(false);
  const [points, setPoints] = useState<WorkspaceCheckpoint[]>([]);
  const [action, setAction] = useState("");
  const [error, setError] = useState("");
  const [output, setOutput] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    if (!historyOpen) return;
    let active = true;
    void workspaceApi.checkpoints(projectId).then(({ checkpoints }) => {
      if (active) setPoints(checkpoints);
    }).catch((cause: unknown) => {
      if (active) setError(cause instanceof Error ? cause.message : "Could not load checkpoints");
    });
    return () => { active = false; };
  }, [historyOpen, projectId, refreshKey]);

  async function perform(label: string, run: () => Promise<void>) {
    if (action) return;
    setAction(label);
    setError("");
    setNotice("");
    try {
      await run();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Workspace action failed");
    } finally {
      setAction("");
    }
  }

  async function stopPreview() {
    await workspaceApi.action(projectId, "stop-preview");
    onPreviewStop?.();
  }

  const busy = Boolean(action);
  return (
    <section className="workspace-tools" aria-label="Workspace controls">
      <div className="workspace-tools-bar">
        <div className="studio-tool-group" role="group" aria-label="Dev server">
          <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!enabled || busy || !onPreviewStart} onClick={() => void perform("Starting the dev server…", async () => { await onPreviewStart?.(); })}><Play aria-hidden /><span className="studio-tool-label">Run</span></button>
          <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!enabled || busy} onClick={() => void perform("Stopping the dev server…", stopPreview)}><Square aria-hidden /><span className="studio-tool-label">Stop</span></button>
          <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!enabled || busy || !onPreviewStart} onClick={() => void perform("Restarting the dev server…", async () => { await stopPreview(); await onPreviewStart?.(); })}><RotateCw aria-hidden /><span className="studio-tool-label">Restart</span></button>
        </div>
        <span className="studio-tool-divider" aria-hidden />
        <div className="studio-tool-group" role="group" aria-label="Commands">
          {(["build", "test"] as const).map((command) => <button type="button" key={command} className="sy-btn sy-btn--ghost sy-btn--sm" disabled={!enabled || busy} onClick={() => void perform(`Running ${command}…`, async () => { setOutput(""); const result = await workspaceApi.action(projectId, command); setOutput(result.content); })}><Terminal aria-hidden /><span className="studio-tool-label">{command === "build" ? "Build" : "Test"}</span></button>)}
        </div>
        <span className="studio-tool-divider" aria-hidden />
        <div className="studio-tool-group" role="group" aria-label="Source">
          <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" aria-expanded={historyOpen} aria-pressed={historyOpen} onClick={() => setHistoryOpen((open) => !open)}><History aria-hidden /><span className="studio-tool-label">Checkpoints</span></button>
          <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={busy} onClick={() => void perform("Preparing the ZIP…", () => workspaceApi.download(projectId, slug))}><Archive aria-hidden /><span className="studio-tool-label">Download ZIP</span></button>
        </div>
        {action && <p role="status" className="studio-tool-status"><span className="sy-dot" data-tone="brand" data-pulse="true" aria-hidden />{action}</p>}
      </div>
      {notice && <p role="status" className="studio-tool-note">{notice}</p>}
      {error && <p role="alert" className="studio-tool-note is-error">{error}</p>}
      {historyOpen && (
        <div className="workspace-history">
          <div className="workspace-history-heading">
            <div>
              <strong>Checkpoints</strong>
              <span>Snapshots of the source you can return to. Restoring saves the current source first.</span>
            </div>
            <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" disabled={busy || hasUnsaved} onClick={() => void perform("Saving a checkpoint…", async () => {
              await workspaceApi.checkpoint(projectId);
              setPoints((await workspaceApi.checkpoints(projectId)).checkpoints);
            })}>Save checkpoint</button>
          </div>
          {hasUnsaved && <p className="studio-tool-note">Save your open edits before you save or restore a checkpoint.</p>}
          {points.length === 0 && <p className="studio-tool-note">No checkpoints yet. Save one before a risky change.</p>}
          {points.map((point) => <div className="workspace-history-row" key={point.id}>
            <time dateTime={point.createdAt}>{new Date(point.createdAt).toLocaleString()}</time>
            <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={busy || hasUnsaved} onClick={() => {
              if (!window.confirm("Replace workspace source with this checkpoint? Shipyard saves the current source as an undo checkpoint.")) return;
              void perform("Restoring the workspace…", async () => {
                onRestoring(true);
                try {
                  await workspaceApi.restore(projectId, point.id);
                  onRestored();
                  setNotice("Workspace restored. An undo checkpoint was saved.");
                  setPoints((await workspaceApi.checkpoints(projectId)).checkpoints);
                } finally {
                  onRestoring(false);
                }
              });
            }}>Restore</button>
          </div>)}
        </div>
      )}
      {output && <details open className="workspace-command-output"><summary>Command output</summary><pre tabIndex={0}>{output}</pre></details>}
    </section>
  );
}
