"use client";

import { useEffect, useState } from "react";
import { Archive, History, Play, RotateCw, Square, Terminal } from "lucide-react";
import { Button } from "@/components/ui/button";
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

  return (
    <section className="workspace-tools" aria-label="Workspace controls">
      <div className="workspace-tools-bar">
        <Button size="sm" variant="ghost" disabled={!!action} onClick={() => void perform("Downloading ZIP…", () => workspaceApi.download(projectId, slug))}><Archive /> Download ZIP</Button>
        <Button size="sm" variant="ghost" aria-expanded={historyOpen} onClick={() => setHistoryOpen((open) => !open)}><History /> Checkpoints</Button>
        <Button size="sm" variant="ghost" disabled={!enabled || !!action || !onPreviewStart} onClick={() => void perform("Starting preview…", async () => { await onPreviewStart?.(); })}><Play /> Run</Button>
        <Button size="sm" variant="ghost" disabled={!enabled || !!action} onClick={() => void perform("Stopping preview…", stopPreview)}><Square /> Stop</Button>
        <Button size="sm" variant="ghost" disabled={!enabled || !!action || !onPreviewStart} onClick={() => void perform("Restarting preview…", async () => { await stopPreview(); await onPreviewStart?.(); })}><RotateCw /> Restart</Button>
        {(["build", "test"] as const).map((command) => <Button key={command} size="sm" variant="ghost" disabled={!enabled || !!action} onClick={() => void perform(`Running ${command}…`, async () => { setOutput(""); const result = await workspaceApi.action(projectId, command); setOutput(result.content); })}><Terminal /> {command === "build" ? "Build" : "Test"}</Button>)}
      </div>
      {action && <p role="status">{action}</p>}
      {notice && <p role="status">{notice}</p>}
      {error && <p role="alert">{error}</p>}
      {historyOpen && (
        <div className="workspace-history">
          <div className="workspace-history-heading"><strong>Source checkpoints</strong><Button size="sm" variant="outline" disabled={!!action || hasUnsaved} onClick={() => void perform("Saving checkpoint…", async () => {
            await workspaceApi.checkpoint(projectId);
            setPoints((await workspaceApi.checkpoints(projectId)).checkpoints);
          })}>Save checkpoint</Button></div>
          {hasUnsaved && <p>Save your open edits before capturing or restoring a checkpoint.</p>}
          {points.length === 0 && <p>No checkpoints yet.</p>}
          {points.map((point) => <div className="workspace-history-row" key={point.id}>
            <time dateTime={point.createdAt}>{new Date(point.createdAt).toLocaleString()}</time>
            <Button size="sm" variant="ghost" disabled={!!action || hasUnsaved} onClick={() => {
              if (!window.confirm("Replace workspace source with this checkpoint? Shipyard saves the current source as an undo checkpoint.")) return;
              void perform("Restoring workspace…", async () => {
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
            }}>Restore</Button>
          </div>)}
        </div>
      )}
      {output && <details open className="workspace-command-output"><summary>Command output</summary><pre tabIndex={0}>{output}</pre></details>}
    </section>
  );
}
