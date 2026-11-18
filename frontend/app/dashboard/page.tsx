"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight, ArrowUpRight, BookOpen, CloudUpload, ExternalLink, Folder, GitBranch, Layers2, Loader2, Plus, RefreshCw, Search, Settings2 } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { CanvasDrawing } from "@/components/CanvasDrawing";
import { CreateProjectModal } from "@/components/CreateProjectModal";
import { ProjectCard } from "@/components/ProjectCard";
import { StarterArtwork } from "@/components/StarterArtwork";
import { GitHubRepositoryDialog } from "@/components/GitHubRepositoryDialog";
import { RateLimitToast, useRateLimitHandler } from "@/components/RateLimitToast";
import { SettingsPanel } from "@/components/SettingsPanel";
import { useAuth } from "@/components/AuthProvider";
import { api } from "@/lib/api";
import { ApiError, type Project, type Template } from "@/lib/types";
import { STARTER_INTENT_KEY, starterIntent } from "@/lib/starter-intent";
import "./dashboard.css";

const FALLBACK_TEMPLATES: Template[] = [{
  id: "nextjs-postgres", name: "Next.js + Postgres",
  description: "A Next.js app with Drizzle ORM and a dedicated Postgres database.",
  stack: ["Next.js", "Postgres", "Drizzle"],
}];

const sections = [
  { title: "Projects", icon: Folder },
  { title: "Deployments", icon: CloudUpload },
  { title: "Starter library", icon: BookOpen },
] as const;
type Section = typeof sections[number]["title"];

export default function DashboardPage() {
  const { token, ready, disconnect } = useAuth();
  const router = useRouter();
  const { rateLimitError, dismissRateLimit, handleError } = useRateLimitHandler();
  const [section, setSection] = useState<Section>("Projects");
  const [query, setQuery] = useState("");
  const [projects, setProjects] = useState<Project[]>([]);
  const [templates, setTemplates] = useState<Template[]>(FALLBACK_TEMPLATES);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [loadFailed, setLoadFailed] = useState(false);
  const [newProject, setNewProject] = useState<{ starter?: string } | null>(null);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const initialIntent = useRef(false);

  useEffect(() => {
    if (ready && !token) {
      const starter = starterIntent(new URLSearchParams(window.location.search).get("starter"));
      router.replace(starter ? `/login?starter=${starter}` : "/login");
    }
  }, [ready, token, router]);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    setLoadFailed(false);
    try {
      const [projRes, tmplRes] = await Promise.all([
        api.listProjects(), api.listTemplates().catch(() => ({ templates: FALLBACK_TEMPLATES })),
      ]);
      setProjects(projRes.projects ?? []);
      setTemplates(tmplRes.templates?.length ? tmplRes.templates : FALLBACK_TEMPLATES);
    } catch (err) {
      setLoadFailed(true);
      if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
        disconnect();
        router.replace("/login?auth_error=Your%20session%20expired.%20Sign%20in%20again%20to%20continue.");
        return;
      }
      if (!handleError(err)) setError(err instanceof Error ? err.message : "Could not load workspace");
    } finally {
      setLoading(false);
    }
  }, [handleError, disconnect, router]);

  useEffect(() => { if (token) void load(); }, [token, load]);

  useEffect(() => {
    if (!token || loading || loadFailed || initialIntent.current) return;
    initialIntent.current = true;
    const url = new URL(window.location.href);
    if (url.searchParams.has("github_connected") || url.searchParams.has("github_error")) {
      setImportOpen(true);
      return;
    }
    let starter = starterIntent(url.searchParams.get("starter"));
    try {
      starter ??= starterIntent(sessionStorage.getItem(STARTER_INTENT_KEY));
      sessionStorage.removeItem(STARTER_INTENT_KEY);
    } catch { /* Optional handoff from the public starter gallery. */ }
    if (starter && templates.some((item) => item.id === starter)) setNewProject({ starter });
    if (url.searchParams.has("starter")) {
      url.searchParams.delete("starter");
      window.history.replaceState(window.history.state, "", url);
    }
  }, [token, loading, loadFailed, templates]);

  function closeImport() {
    setImportOpen(false);
    const url = new URL(window.location.href);
    url.searchParams.delete("github_connected");
    url.searchParams.delete("github_error");
    window.history.replaceState(window.history.state, "", url);
  }

  function openCreate(starter?: string) {
    setCreateError(null);
    setNewProject({ starter });
  }

  async function handleCreate(name: string, template: string, designPreset?: string) {
    setCreating(true);
    setCreateError(null);
    try {
      const project = await api.createProject({ name, template, designPreset });
      setNewProject(null);
      router.push(`/projects/${project.id}`);
    } catch (err) {
      handleError(err);
      setCreateError(err instanceof Error ? err.message : "Could not create project");
    } finally {
      setCreating(false);
    }
  }

  if (!ready || !token) return <div className="loading-screen" role="status">Opening your workspace…</div>;

  const deployed = projects.filter((p) => p.deployUrl);
  const filtered = projects.filter((p) => `${p.name} ${p.slug}`.toLowerCase().includes(query.trim().toLowerCase()));
  const newButton = <button className="dock-action primary" onClick={() => openCreate()}><Plus size={16} />New project</button>;
  const starterGallery = (items: Template[]) => (
    <div className="dock-starters">
      {items.map((item) => (
        <button className="dock-starter" key={item.id} onClick={() => openCreate(item.id)}>
          <StarterArtwork id={item.id} />
          <span className="dock-starter-copy"><strong>{item.name}</strong><small>{item.stack?.join(" · ") || item.description}</small></span>
          <ArrowUpRight className="dock-starter-arrow" size={15} />
        </button>
      ))}
    </div>
  );

  return (
    <AppShell title="Workspace">
      <div className="dock-dashboard">
        <aside className="dock-rail">
          <nav aria-label="Workspace pages">
            <span className="dock-rail-label">Workspace</span>
            {sections.map(({title, icon: Icon}) => <button key={title} aria-current={section === title ? "page" : undefined}
              onClick={() => { setSection(title); setQuery(""); }}>
              <Icon size={16} strokeWidth={1.65} /><span>{title}</span>
            </button>)}
          </nav>
          <div className="dock-rail-settings"><button onClick={() => setSettingsOpen(true)} aria-label="Workspace settings"><Settings2 size={16} strokeWidth={1.65} /><span>Settings</span></button></div>
        </aside>
        <div className="dock-main">
          <header className="dock-page-head">
            <div><p className="dock-kicker">Development workspace</p><h1>{section}</h1></div>
            <div className="dock-head-actions">
              <button className="dock-action secondary" onClick={() => setImportOpen(true)}><GitBranch size={15} />Import from GitHub</button>
              {newButton}
            </div>
          </header>
          {error && <p role="alert" className="dock-form-error">{error}</p>}
          {loading ? <div className="dock-feedback" role="status"><Loader2 size={21} className="animate-spin" />Loading your workspace…</div>
            : loadFailed ? <div className="dock-feedback"><p>Projects could not be loaded.</p><button className="dock-action secondary" onClick={() => void load()}><RefreshCw size={14} />Try again</button></div>
            : <div className="dock-view" key={section}>
              {section === "Projects" && <>
                {projects.length === 0 ? (
                  <section className="dock-first-project">
                    <div><span className="dock-first-symbol"><Layers2 size={22} strokeWidth={1.45} /></span>
                      <h2>Build your first project.</h2><p>Choose a starter or bring a repository. Your code, chat, and preview will open together in the studio.</p>
                      <button className="dock-text-button" onClick={() => openCreate()}>Choose a starter <ArrowRight size={15} /></button>
                    </div>
                    <CanvasDrawing />
                  </section>
                ) : (
                  <section aria-labelledby="all-projects-title">
                    <div className="dock-section-head">
                      <h2 id="all-projects-title">All projects <span>{projects.length}</span></h2>
                      <div className="dock-list-tools"><label className="dock-search"><Search size={14} /><input type="search" aria-label="Search projects" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search projects" /></label>
                        <button className="dock-icon-button" onClick={() => void load()} aria-label="Refresh projects" title="Refresh projects"><RefreshCw size={15} /></button>
                      </div>
                    </div>
                    <div className="dock-projects">{filtered.map((project) => <ProjectCard key={project.id} project={project} templateName={templates.find((item) => item.id === project.template)?.name} />)}</div>
                    {filtered.length === 0 && <div className="dock-feedback"><p>No projects match “{query}”.</p><button className="dock-text-button" onClick={() => setQuery("")}>Clear search</button></div>}
                  </section>
                )}
                <section className="dock-starter-section" aria-labelledby="starter-title">
                  <div className="dock-section-head"><h2 id="starter-title">Start from a template</h2>
                    {templates.length > 3 && <button className="dock-text-button muted" onClick={() => setSection("Starter library")}>View all <ArrowRight size={14} /></button>}
                  </div>
                  {starterGallery(templates.slice(0, 3))}
                </section>
              </>}
              {section === "Starter library" && <section><p className="dock-section-intro">Choose a starting point for your next project. Each starter opens as editable source code.</p>{starterGallery(templates)}</section>}
              {section === "Deployments" && (deployed.length ? <section>
                <div className="dock-section-head"><h2>Live deployments <span>{deployed.length}</span></h2><button className="dock-icon-button" onClick={() => void load()} aria-label="Refresh deployments"><RefreshCw size={15} /></button></div>
                <div className="dock-deployments">{deployed.map((project) => <div key={project.id}>
                  <ProjectCard project={project} templateName={templates.find((item) => item.id === project.template)?.name} />
                  <a className="dock-deployed-url" href={project.deployUrl} target="_blank" rel="noreferrer">{project.deployUrl}<ExternalLink size={13} /></a>
                </div>)}</div>
              </section> : <section className="dock-feedback"><CloudUpload size={27} strokeWidth={1.35} /><h2>No live deployments yet</h2>
                <p>Live project URLs appear here when a deployment is available.</p><button className="dock-text-button" onClick={() => projects.length ? setSection("Projects") : openCreate()}>
                  {projects.length ? "Open projects" : "Create a project"}<ArrowRight size={14} /></button></section>)}
            </div>}
        </div>
      </div>
      {newProject && <CreateProjectModal templates={templates} initialTemplate={newProject.starter} onClose={() => { if (!creating) setNewProject(null); }} onCreate={handleCreate} loading={creating} error={createError} />}
      {importOpen && <GitHubRepositoryDialog purpose="import" onClose={closeImport} />}
      <SettingsPanel open={settingsOpen} onClose={() => setSettingsOpen(false)} onError={(err) => { if (!handleError(err)) setError(err instanceof Error ? err.message : "Settings error"); }} />
      <RateLimitToast error={rateLimitError} onDismiss={dismissRateLimit} />
    </AppShell>
  );
}
