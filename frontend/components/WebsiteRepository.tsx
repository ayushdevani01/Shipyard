"use client";
import { useEffect, useState, type RefObject } from "react";
import { ArrowUpRight, RefreshCw } from "lucide-react";
import { githubApi, type GitHubRepository, type GitHubStatus } from "@/lib/github-api";
import { SelectField } from "./SelectField";

export function WebsiteRepository({ projectId, value, onChange, onSetup, container, disabled }: {
  projectId: string; value: string; onChange: (value: string) => void; onSetup: () => void;
  container: RefObject<HTMLDialogElement | null>; disabled: boolean;
}) {
  const [status, setStatus] = useState<GitHubStatus>();
  const [repos, setRepos] = useState<GitHubRepository[]>([]);
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    let active = true; setLoading(true); setError("");
    void githubApi.status().then(async next => {
      if (!active) return; setStatus(next);
      if (next.publish.connected) { const list = await githubApi.repositories("publish"); if (active) setRepos(list.repositories.filter(repo => repo.private)); }
    }).catch(cause => { if (active) setError(cause instanceof Error ? cause.message : "Could not load repositories."); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [refresh]);
  useEffect(() => { const focus = () => setRefresh(v => v + 1); window.addEventListener("focus", focus); return () => window.removeEventListener("focus", focus); }, []);
  return <section className="publish-repository" aria-label="Website source repository">
    <div className="publish-section-head"><h3>Private source repository</h3><button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" aria-label="Refresh repositories" onClick={() => setRefresh(v => v + 1)} disabled={disabled || loading}><RefreshCw size={13} /></button></div>
    <p className="dlg-note">Connect the Shipyard Publish App once and grant Only select repositories access. Website updates use a dedicated branch in your chosen private repository.</p>
    {error && <p className="dlg-alert" role="alert">{error}</p>}
    {status?.publish.connected ? <SelectField id="website-repository" label="Private repository" value={value} onChange={onChange}
      options={repos.map(repo => ({ value: String(repo.id), label: repo.full_name }))} placeholder={loading ? "Loading repositories…" : "Choose a private repository"} portalContainer={container} disabled={disabled || loading} /> :
      <a className="sy-btn sy-btn--secondary" href={githubApi.authorizeUrl("publish", `/projects/${projectId}?website_publish=1`)}>Connect GitHub<ArrowUpRight size={13} /></a>}
    <div className="publish-section-head">
      <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={disabled} onClick={onSetup}>Create a private repository</button>
      {status?.publish.installUrl && <a className="sy-btn sy-btn--ghost sy-btn--sm" href={status.publish.installUrl} target="_blank" rel="noreferrer">Manage repository access<ArrowUpRight size={13} /></a>}
    </div>
  </section>;
}
