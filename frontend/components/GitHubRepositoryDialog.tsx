"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { GitBranch, Loader2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  githubApi,
  type GitHubPurpose,
  type GitHubRepository,
  type GitHubStatus,
} from "@/lib/github-api";
import "./github-dialog.css";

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
  const [error, setError] = useState("");
  const [result, setResult] = useState<{ url: string; sha: string }>();
  const isImport = purpose === "import";
  const app = status?.[purpose];
  const returnPath = projectId ? `/projects/${projectId}` : "/dashboard";
  const selectedHead = head?.repositoryId === repositoryId ? head : undefined;

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    const callbackError = new URLSearchParams(window.location.search).get(
      "github_error",
    );
    if (callbackError) setError(callbackError);
    return () => element?.close();
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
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
        if (active)
          setError(
            err instanceof Error ? err.message : "Could not load GitHub",
          );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [purpose]);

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
        if (active)
          setError(
            err instanceof Error ? err.message : "Could not load branch",
          );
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
      setError(err instanceof Error ? err.message : "GitHub request failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <dialog
      ref={dialog}
      className="github-dialog"
      aria-labelledby="github-dialog-title"
      onCancel={(e) => {
        if (busy) e.preventDefault();
        else onClose();
      }}
    >
      <div className="flex items-center justify-between gap-4 mb-4">
        <h2
          id="github-dialog-title"
          className="flex items-center gap-2 text-base font-medium"
        >
          <GitBranch className="size-4" />{" "}
          {isImport ? "Import from GitHub" : "Publish to GitHub"}
        </h2>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Close GitHub"
          disabled={busy}
          onClick={onClose}
        >
          <X />
        </Button>
      </div>
      <p className="text-sm text-muted-foreground mb-5">
        {isImport
          ? "Read-only access to the repositories you select. Publishing is authorized separately."
          : "Write access is requested by the separate Publish App. Nothing is published automatically."}
      </p>
      {loading ? (
        <p role="status" className="flex items-center gap-2">
          <Loader2 className="size-4 animate-spin" /> Loading GitHub…
        </p>
      ) : !status?.signedIn ? (
        <p className="text-sm">
          Sign in with GitHub to connect repositories. The local playground
          remains available for testing the editor and chat.
        </p>
      ) : !app?.configured ? (
        <p className="text-sm">
          The {purpose === "import" ? "Import" : "Publish"} App is not
          configured on this server yet.
        </p>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-3 mb-5 text-sm">
            <a
              className="underline underline-offset-4"
              href={app.installUrl}
              target="_blank"
              rel="noreferrer"
            >
              {app.connected
                ? "Manage selected repositories"
                : "1. Install for selected repositories"}{" "}
              ↗
            </a>
            <a
              className="underline underline-offset-4"
              href={githubApi.authorizeUrl(purpose, returnPath)}
            >
              {app.connected ? "Reconnect" : "2. Connect account"}
            </a>
            {app.connected && (
              <Button
                variant="ghost"
                size="xs"
                disabled={busy}
                onClick={async () => {
                  setBusy(true);
                  try {
                    await githubApi.disconnect(purpose);
                    onClose();
                  } catch (e) {
                    setError(
                      e instanceof Error ? e.message : "Disconnect failed",
                    );
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                Disconnect
              </Button>
            )}
          </div>
          {app.connected && !result && (
            <form onSubmit={submit} className="grid gap-4">
              {!isImport && (
                <label className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={createNew}
                    onChange={(e) => {
                      setCreateNew(e.target.checked);
                      setError("");
                    }}
                    disabled={busy}
                  />{" "}
                  Create a new private repository in my personal account
                </label>
              )}
              {!createNew && (
                <label className="grid gap-2 text-sm">
                  Repository
                  <select
                    className="github-input"
                    value={repositoryId}
                    required
                    disabled={busy}
                    onChange={(e) => {
                      setRepositoryId(e.target.value);
                      setError("");
                    }}
                  >
                    <option value="">Choose a selected repository</option>
                    {repos.map((repo) => (
                      <option key={repo.id} value={repo.id}>
                        {repo.full_name}
                        {repo.private ? " · private" : " · public"}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              {(isImport || createNew) && (
                <label className="grid gap-2 text-sm">
                  {isImport ? "Project name (optional)" : "New repository name"}
                  <input
                    className="github-input"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    maxLength={100}
                    required={createNew}
                    disabled={busy}
                    placeholder={
                      createNew ? "my-nextjs-app" : "Use repository name"
                    }
                  />
                </label>
              )}
              {!isImport && (
                <label className="grid gap-2 text-sm">
                  Commit message
                  <input
                    className="github-input"
                    value={message}
                    onChange={(e) => setMessage(e.target.value)}
                    maxLength={500}
                    disabled={busy}
                    required
                  />
                </label>
              )}
              {selectedHead && !createNew && (
                <p className="text-xs text-muted-foreground">
                  Target: {selectedHead.branch} ·{" "}
                  {selectedHead.sha
                    ? selectedHead.sha.slice(0, 7)
                    : "empty repository"}
                  . Existing files with matching paths will be updated. Remote
                  files absent from the workspace are kept.
                </p>
              )}
              <p className="text-xs text-muted-foreground">
                {isImport
                  ? "Next.js apps only for now. Importing copies source files; starting the project runs its development scripts locally. Secret files and build output are excluded."
                  : "Publishes saved files. Secret files, agent state and GitHub workflows are excluded. Save editor changes before publishing."}
              </p>
              <Button
                type="submit"
                disabled={
                  busy ||
                  (createNew ? !name.trim() : !repositoryId) ||
                  (!isImport && !createNew && !selectedHead)
                }
              >
                {busy && <Loader2 className="animate-spin" />}
                {busy
                  ? isImport
                    ? "Importing…"
                    : "Publishing…"
                  : isImport
                    ? "Import project"
                    : "Publish saved files"}
              </Button>
            </form>
          )}
        </>
      )}
      {result && (
        <p role="status" className="text-sm">
          Published commit {result.sha.slice(0, 7)}.{" "}
          <a
            className="underline"
            href={result.url}
            target="_blank"
            rel="noreferrer"
          >
            Open repository ↗
          </a>
        </p>
      )}
      {error && (
        <p role="alert" className="text-sm text-destructive mt-4">
          {error}
        </p>
      )}
    </dialog>
  );
}
