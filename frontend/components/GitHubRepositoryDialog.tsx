"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowUpRight, Check, FolderGit2, GitCommitHorizontal, Loader2, RefreshCw, X } from "lucide-react";
import { SelectField } from "@/components/SelectField";
import {
  githubApi,
  type GitHubPurpose,
  type GitHubRepository,
  type GitHubStatus,
} from "@/lib/github-api";
import "./dialog.css";

interface Props {
  purpose: GitHubPurpose;
  projectId?: string;
  onClose: () => void;
}

// Mount only while open, so closing resets the selection and confirmation.
export function GitHubRepositoryDialog({ purpose, projectId, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const router = useRouter();
  const [status, setStatus] = useState<GitHubStatus>();
  const [repos, setRepos] = useState<GitHubRepository[]>([]);
  const [repositoryId, setRepositoryId] = useState("");
  const [name, setName] = useState("");
  const [createNew, setCreateNew] = useState(false);
  const [message, setMessage] = useState("Update from Shipyard");
  const [head, setHead] = useState<{
    sha: string;
    branch: string;
    repositoryId: string;
  }>();
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [reloadKey, setReloadKey] = useState(0);
  const [error, setError] = useState("");
  const [result, setResult] = useState<{ url: string; sha: string }>();
  const isImport = purpose === "import";
  const app = status?.[purpose];
  const returnPath = projectId ? `/projects/${projectId}` : "/dashboard";
  const selectedHead = head?.repositoryId === repositoryId ? head : undefined;

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    const callbackError = new URLSearchParams(window.location.search).get("github_error");
    if (callbackError) setError(callbackError);
    return () => element?.close();
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setRepos([]);
    setRepositoryId("");
    githubApi
      .status()
      .then(async (next) => {
        if (!active) return;
        setStatus(next);
        if (next.signedIn && next[purpose].connected) {
          const list = await githubApi.repositories(purpose);
          if (active) setRepos(list.repositories);
        }
      })
      .catch((err: unknown) => {
        if (active) setError(err instanceof Error ? err.message : "GitHub couldn’t be reached.");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [purpose, reloadKey]);

  useEffect(() => {
    if (!app?.connected || busy) return;
    const refresh = () => { setError(""); setReloadKey((value) => value + 1); };
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [app?.connected, busy]);

  useEffect(() => {
    setHead(undefined);
    if (isImport || !repositoryId || createNew) return;
    let active = true;
    githubApi
      .head(Number(repositoryId))
      .then((next) => {
        if (active) setHead({ ...next, repositoryId });
      })
      .catch((err: unknown) => {
        if (active) setError(err instanceof Error ? err.message : "The branch couldn’t load.");
      });
    return () => {
      active = false;
    };
  }, [repositoryId, isImport, createNew]);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (isImport) {
        const project = await githubApi.import(Number(repositoryId), name);
        onClose();
        router.push(`/projects/${project.id}`);
      } else if (projectId) {
        const published = await githubApi.publish(
          projectId,
          createNew
            ? { newName: name, message }
            : {
                repositoryId: Number(repositoryId),
                expectedHead: selectedHead?.sha,
                message,
              },
        );
        setResult(published);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "GitHub didn’t accept the request.");
    } finally {
      setBusy(false);
    }
  }

  async function disconnectApp() {
    setBusy(true);
    try {
      await githubApi.disconnect(purpose);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Disconnect failed. Try again.");
    } finally {
      setBusy(false);
    }
  }

  const canSubmit = !(
    busy ||
    (createNew ? !name.trim() : !repositoryId) ||
    (!isImport && !createNew && !selectedHead)
  );

  const errorAlert = error ? <p role="alert" className="dlg-alert">{error}</p> : null;

  return (
    <dialog
      ref={dialog}
      className="dlg dlg-github"
      aria-labelledby="github-dialog-title"
      aria-describedby="github-dialog-desc"
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) onClose();
      }}
    >
      <header className="dlg-head">
        <span className="dlg-icon">{isImport ? <FolderGit2 size={16} strokeWidth={1.75} /> : <GitCommitHorizontal size={16} strokeWidth={1.75} />}</span>
        <div>
          <h2 id="github-dialog-title" className="dlg-title">{isImport ? "Import from GitHub" : "Publish to GitHub"}</h2>
          <p id="github-dialog-desc" className="dlg-desc">
            {isImport
              ? "Open a repository as a new project. Import uses read-only access to the repositories you select."
              : "Commit your saved workspace files to a repository you choose. Nothing is pushed until you publish."}
          </p>
        </div>
        <button type="button" className="dlg-close" aria-label="Close GitHub" disabled={busy} onClick={onClose}><X size={16} strokeWidth={1.75} /></button>
      </header>

      {loading ? (
        <div className="dlg-body"><p role="status" className="dlg-status"><Loader2 size={14} className="animate-spin" />Checking your GitHub connection…</p></div>
      ) : !status?.signedIn ? (
        <div className="dlg-body">
          <p className="dlg-note">Sign in with GitHub to connect repositories. The local playground still works for trying the editor and chat.</p>
          {errorAlert}
        </div>
      ) : !app?.configured ? (
        <div className="dlg-body">
          <p className="dlg-note">The GitHub {isImport ? "import" : "publish"} app isn’t configured on this server yet. See docs/github-setup.md.</p>
          {errorAlert}
        </div>
      ) : result ? (
        <div className="dlg-body">
          <p role="status" className="dlg-success">
            <Check size={15} strokeWidth={2} aria-hidden />
            Published commit <code className="sy-mono">{result.sha.slice(0, 7)}</code>
            <a href={result.url} target="_blank" rel="noreferrer">Open repository<span className="sr-only"> (opens in a new tab)</span></a>
          </p>
          {errorAlert}
        </div>
      ) : (
        <form onSubmit={submit}>
          <div className="dlg-body">
            <ol className="dlg-steps" aria-label="GitHub connection">
              <li>
                <span className="dlg-step-label">
                  {app.connected ? "Repository access" : "Install the GitHub app"}
                  <small>{app.connected ? "Choose which repositories Shipyard can see." : "GitHub asks which repositories to allow."}</small>
                </span>
                <a className="sy-btn sy-btn--secondary sy-btn--sm" href={app.installUrl} target="_blank" rel="noreferrer">
                  {app.connected ? "Manage" : "Install"}<ArrowUpRight strokeWidth={1.75} />
                  <span className="sr-only">(opens GitHub in a new tab)</span>
                </a>
              </li>
              <li>
                <span className="dlg-step-label">
                  {app.connected ? "Account connected" : "Connect your GitHub account"}
                  <small>{app.connected ? "Reconnect if repositories are missing." : "Use the same account you signed in with."}</small>
                </span>
                {app.connected && <span className="sy-chip" data-tone="ok"><span className="sy-dot" data-tone="ok" />Connected</span>}
                <a className="sy-btn sy-btn--secondary sy-btn--sm" href={githubApi.authorizeUrl(purpose, returnPath)}>{app.connected ? "Reconnect" : "Connect"}</a>
              </li>
            </ol>

            {app.connected && (
              <>
                {!isImport && (
                  <label className="dlg-check">
                    <input type="checkbox" checked={createNew} disabled={busy}
                      onChange={(e) => { setCreateNew(e.target.checked); setError(""); }} />
                    Create a new private repository in my personal account
                  </label>
                )}
                {!createNew && (
                  <div className="sy-field">
                    <div className="dlg-repository-label">
                      <label htmlFor="github-repository">Repository</label>
                      <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={busy}
                        onClick={() => { setError(""); setReloadKey((value) => value + 1); }}>
                        <RefreshCw size={13} strokeWidth={1.75} aria-hidden />Refresh
                      </button>
                    </div>
                    <SelectField id="github-repository" label="Repository" value={repositoryId} required disabled={busy || repos.length === 0}
                      portalContainer={dialog}
                      placeholder={repos.length ? "Choose a repository" : "No accessible repositories"}
                      options={repos.map((repo) => ({ value: String(repo.id), label: `${repo.full_name} (${repo.private ? "private" : "public"})` }))}
                      onChange={(value) => { setRepositoryId(value); setError(""); }} />
                  </div>
                )}
                {(isImport || createNew) && (
                  <label className="sy-field">
                    {isImport ? "Project name (optional)" : "New repository name"}
                    <input className="sy-input" value={name} onChange={(e) => setName(e.target.value)} maxLength={100}
                      required={createNew} disabled={busy} placeholder={createNew ? "kiln-and-clay" : "Uses the repository name"} />
                  </label>
                )}
                {!isImport && (
                  <label className="sy-field">
                    Commit message
                    <input className="sy-input" value={message} onChange={(e) => setMessage(e.target.value)} maxLength={500} disabled={busy} required />
                  </label>
                )}
                {selectedHead && !createNew && (
                  <p className="dlg-target">
                    <GitCommitHorizontal size={14} strokeWidth={1.75} aria-hidden />
                    <span>Target <code className="sy-mono">{selectedHead.branch}</code> at <code className="sy-mono">{selectedHead.sha ? selectedHead.sha.slice(0, 7) : "empty repository"}</code>.</span>
                    <span>Files with matching paths are updated; remote files missing from the workspace are kept.</span>
                  </p>
                )}
                <p className="dlg-note">
                  {isImport
                    ? "Next.js apps only for now. Import copies source files, and starting the project runs its development scripts. Secret files and build output are left out."
                    : "Publishes saved files only, so save editor changes first. Secret files, agent state and GitHub workflows are left out."}
                </p>
              </>
            )}
            {errorAlert}
          </div>
          <footer className="dlg-foot">
            {app.connected && (
              <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm dlg-foot-left" disabled={busy} onClick={() => void disconnectApp()}>Disconnect</button>
            )}
            <button type="button" className="sy-btn sy-btn--ghost" disabled={busy} onClick={onClose}>Cancel</button>
            {app.connected && (
              <button type="submit" className="sy-btn sy-btn--primary" disabled={!canSubmit}>
                {busy && <Loader2 size={14} className="animate-spin" />}
                {busy ? (isImport ? "Importing…" : "Publishing…") : isImport ? "Import project" : "Publish saved files"}
              </button>
            )}
          </footer>
        </form>
      )}
    </dialog>
  );
}
