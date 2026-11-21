"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import {
  ArrowRight, CloudUpload, Eye, FolderGit2, Home, LayoutGrid, Loader2, Plus, RefreshCw, Search, Settings2,
} from "lucide-react";
import { AppShell, SHELL_VIEWS, type ShellView } from "@/components/AppShell";
import { CommandFinder, type FinderItem } from "@/components/CommandFinder";
import { CreateProjectModal, type CreateProjectInput } from "@/components/CreateProjectModal";
import { ProjectRow } from "@/components/ProjectCard";
import { PromptComposer, type PromptComposerHandle } from "@/components/PromptComposer";
import { StarterArtwork, StarterGlyph } from "@/components/StarterArtwork";
import { StarterPreviewDialog } from "@/components/StarterPreviewDialog";
import { SelectField } from "@/components/SelectField";
import { FigureDeployment } from "@/components/landing/Figures";
import { GitHubRepositoryDialog } from "@/components/GitHubRepositoryDialog";
import { RateLimitToast, useRateLimitHandler } from "@/components/RateLimitToast";
import { SettingsPanel } from "@/components/SettingsPanel";
import { useAuth } from "@/components/AuthProvider";
import { api } from "@/lib/api";
import { ApiError, type Project, type Template } from "@/lib/types";
import { STARTER_INTENT_KEY, starterIntent } from "@/lib/starter-intent";
import { matchesTemplate } from "@/lib/template-search";
import {
  clearDraftPrompt, peekDraftPrompt, projectNameFromPrompt, setFirstPrompt, suggestStarter,
} from "@/lib/prompt-handoff";
import "./dashboard.css";

const FALLBACK_TEMPLATES: Template[] = [{
  id: "nextjs-postgres", name: "Next.js + Postgres",
  description: "A Next.js app with Drizzle ORM and a dedicated Postgres database.",
  stack: ["Next.js", "Postgres", "Drizzle"],
}];

const STARTER_ORDER = [
  "react-animated-vela", "react-animated-offday", "web-animated-isometria", "react-animated-lattice-drift",
  "react-lume-studio", "react-animated-aviary", "react-animated-aura", "web-animated-heliodon",
  "web-animated-nebula-drift", "web-animated-chroma", "web-animated-neon-sprawl", "web-animated-resonance",
  "web-animated-algorithm", "web-animated-halo-os", "web-animated-sumi", "web-animated-aurum",
  "react-cento-prism", "react-cento-muse", "react-cento-streak", "react-landing", "react-portfolio", "react-dashboard", "nextjs-postgres", "react-vite",
];
const starterRanks = new Map(STARTER_ORDER.map((id, index) => [id, index]));

const VIEW_TITLES: Record<ShellView, string> = { home: "Home", projects: "Projects", deployments: "Deployments", starters: "Starters" };
const isView = (value: string | null): value is ShellView => SHELL_VIEWS.some((item) => item.view === value);

type CreateIntent = { starter?: string; prompt?: string; name?: string; fromPreview?: boolean };

function StarterSkeletons({ size }: { size: "strip" | "library" }) {
  return (
    <ul className={size === "strip" ? "dash-starter-strip" : "dash-starter-grid"} aria-hidden="true">
      {Array.from({ length: size === "strip" ? 4 : 6 }, (_, index) => (
        <li className="dash-starter-skeleton" key={index}>
          <div className="dash-starter-skeleton-art" />
          <div className="dash-starter-skeleton-copy">
            <span />
            <span />
            {size === "library" && <span />}
          </div>
        </li>
      ))}
    </ul>
  );
}

export default function DashboardPage() {
  const { token, ready, disconnect } = useAuth();
  const router = useRouter();
  const { rateLimitError, dismissRateLimit, handleError } = useRateLimitHandler();
  const [view, setView] = useState<ShellView>("home");
  const [query, setQuery] = useState("");
  const [starterQuery, setStarterQuery] = useState("");
  const [starterCategory, setStarterCategory] = useState("");
  const [previewStarter, setPreviewStarter] = useState<Template | null>(null);
  const [draft, setDraft] = useState("");
  const [projects, setProjects] = useState<Project[]>([]);
  const [templates, setTemplates] = useState<Template[]>(FALLBACK_TEMPLATES);
  const [templatesLoaded, setTemplatesLoaded] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [loadFailed, setLoadFailed] = useState(false);
  const [creating, setCreating] = useState<CreateIntent | null>(null);
  const [busy, setBusy] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [finderOpen, setFinderOpen] = useState(false);
  const initialIntent = useRef(false);
  const composer = useRef<PromptComposerHandle>(null);

  useEffect(() => {
    if (ready && !token) {
      const starter = starterIntent(new URLSearchParams(window.location.search).get("starter"));
      router.replace(starter ? `/login?starter=${starter}` : "/login");
    }
  }, [ready, token, router]);

  // Views live in ?view= so links from the studio and the back button work.
  useEffect(() => {
    const sync = () => {
      const next = new URLSearchParams(window.location.search).get("view");
      setView(isView(next) ? next : "home");
    };
    sync();
    window.addEventListener("popstate", sync);
    return () => window.removeEventListener("popstate", sync);
  }, []);

  const navigate = useCallback((next: ShellView) => {
    setView(next);
    setQuery("");
    const url = new URL(window.location.href);
    if (next === "home") url.searchParams.delete("view");
    else url.searchParams.set("view", next);
    if (url.href !== window.location.href) window.history.pushState(window.history.state, "", url);
    document.getElementById("workspace-content")?.focus({ preventScroll: true });
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    setLoadFailed(false);
    try {
      const [projRes] = await Promise.all([
        api.listProjects(),
        api.listTemplates().catch(() => ({ templates: FALLBACK_TEMPLATES })).then((result) => {
          setTemplates(result.templates?.length ? result.templates : FALLBACK_TEMPLATES);
          setTemplatesLoaded(true);
        }),
      ]);
      setProjects(projRes.projects ?? []);
    } catch (err) {
      setLoadFailed(true);
      if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
        disconnect();
        router.replace("/login?auth_error=Your%20session%20expired.%20Sign%20in%20again%20to%20continue.");
        return;
      }
      if (!handleError(err)) setError(err instanceof Error ? err.message : "Could not load your workspace.");
    } finally {
      setLoading(false);
    }
  }, [handleError, disconnect, router]);

  useEffect(() => { if (token) void load(); }, [token, load]);

  const templateIds = useMemo(() => templates.map((item) => item.id), [templates]);

  const openCreate = useCallback((intent: CreateIntent = {}) => {
    setCreateError(null);
    if (intent.prompt) {
      setCreating({
        prompt: intent.prompt,
        starter: intent.starter ?? suggestStarter(intent.prompt, templateIds),
        name: projectNameFromPrompt(intent.prompt),
      });
    } else setCreating(intent);
  }, [templateIds]);

  // One-time intents: GitHub callback, ?starter= from the public gallery, or a prompt typed on the landing page.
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
    const landingPrompt = peekDraftPrompt();
    if (landingPrompt) {
      clearDraftPrompt();
      openCreate({ prompt: landingPrompt, starter: starter && templateIds.includes(starter) ? starter : undefined });
    } else if (starter && templateIds.includes(starter)) {
      openCreate({ starter });
    }
    if (url.searchParams.has("starter")) {
      url.searchParams.delete("starter");
      window.history.replaceState(window.history.state, "", url);
    }
  }, [token, loading, loadFailed, templateIds, openCreate]);

  // ⌘K / Ctrl+K opens the finder.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setFinderOpen((open) => !open);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  function closeImport() {
    setImportOpen(false);
    const url = new URL(window.location.href);
    url.searchParams.delete("github_connected");
    url.searchParams.delete("github_error");
    window.history.replaceState(window.history.state, "", url);
  }

  async function handleCreate({ name, template, designPreset, firstPrompt }: CreateProjectInput) {
    setBusy(true);
    setCreateError(null);
    try {
      const project = await api.createProject({ name, template, designPreset });
      if (firstPrompt) setFirstPrompt(project.id, firstPrompt);
      setDraft("");
      setCreating(null);
      router.push(`/projects/${project.id}`);
    } catch (err) {
      handleError(err);
      setCreateError(err instanceof Error ? err.message : "Could not create the project. Try again.");
    } finally {
      setBusy(false);
    }
  }

  const templateName = (id: string) => templates.find((item) => item.id === id)?.name;
  const sorted = useMemo(
    () => [...projects].sort((a, b) => (b.createdAt ?? "").localeCompare(a.createdAt ?? "")),
    [projects],
  );
  const deployed = sorted.filter((p) => p.deployUrl);
  const q = query.trim().toLowerCase();
  const filtered = sorted.filter((p) => `${p.name} ${p.slug} ${p.githubRepo ?? ""}`.toLowerCase().includes(q));
  const starters = useMemo(() => [...templates].sort((a, b) =>
    (starterRanks.get(a.id) ?? STARTER_ORDER.length) - (starterRanks.get(b.id) ?? STARTER_ORDER.length)
    || a.name.localeCompare(b.name)), [templates]);
  const starterCategories = useMemo(() => [...new Set(templates.flatMap((item) => item.category ? [item.category] : []))].sort(), [templates]);
  const matchingStarters = view === "starters" ? starters.filter((item) => matchesTemplate(item, starterQuery, starterCategory)) : [];
  const suggested = draft.trim() ? suggestStarter(draft, templateIds) : undefined;
  const suggestedTemplate = templates.find((item) => item.id === suggested);

  const finderItems: FinderItem[] = useMemo(() => [
    ...sorted.map((project) => ({
      id: `p-${project.id}`, group: "Projects" as const, label: project.name, hint: project.slug,
      icon: <StarterGlyph id={project.template} size={15} />, run: () => router.push(`/projects/${project.id}`),
    })),
    { id: "a-new", group: "Actions" as const, label: "New project", icon: <Plus size={15} strokeWidth={1.75} />, run: () => openCreate() },
    { id: "a-import", group: "Actions" as const, label: "Import from GitHub", icon: <FolderGit2 size={15} strokeWidth={1.75} />, run: () => setImportOpen(true) },
    { id: "a-keys", group: "Actions" as const, label: "Connect a model key", icon: <Settings2 size={15} strokeWidth={1.75} />, run: () => setSettingsOpen(true) },
    ...SHELL_VIEWS.map(({ view: target, label, icon: Icon }) => ({
      id: `v-${target}`, group: "Go to" as const, label, icon: <Icon size={15} strokeWidth={1.75} />, run: () => navigate(target),
    })),
  ], [sorted, router, openCreate, navigate]);

  if (!ready || !token) return <div className="loading-screen" role="status">Opening your workspace…</div>;

  const viewIcon = { home: Home, projects: LayoutGrid, deployments: CloudUpload, starters: FolderGit2 }[view];
  const ViewIcon = viewIcon;

  const starterTile = (item: Template, size: "strip" | "library", priority: boolean) => (
    <li key={item.id} className={`dash-starter dash-starter--${size}`} data-live-preview={Boolean(item.livePreviewUrl)}>
      <div className="dash-starter-art">
        <StarterArtwork id={item.id} name={item.name} hasPreview={item.hasPreview} priority={priority} />
        {item.livePreviewUrl && (
          <span className="dash-starter-preview-label" aria-hidden="true">
            <Eye size={15} strokeWidth={1.75} aria-hidden />
            Live preview
          </span>
        )}
      </div>
      <div className="dash-starter-details">
        <div className="dash-starter-copy">
          <strong>{item.name}</strong>
          <small>{size === "library" ? item.description : item.stack?.join(" + ")}</small>
        </div>
        {(size === "library" || !item.livePreviewUrl) && (
          <div className="dash-starter-foot">
            {size === "library" && <span className="dash-starter-stack">{item.stack?.join(" + ")}</span>}
            {!item.livePreviewUrl && (
              <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" aria-haspopup="dialog" aria-label={`Use the ${item.name} starter`} onClick={() => openCreate({ starter: item.id })}>
                Use starter
              </button>
            )}
          </div>
        )}
      </div>
      {item.livePreviewUrl && (
        <button type="button" className="dash-starter-preview" aria-haspopup="dialog" aria-label={`Live preview of ${item.name}`} onClick={() => setPreviewStarter(item)} />
      )}
    </li>
  );

  const listState = loading ? (
    <div className="dash-state" role="status"><Loader2 size={16} className="animate-spin" />Loading projects…</div>
  ) : loadFailed ? (
    <div className="dash-state">
      <p>Projects couldn’t load. Check that the Shipyard API is running, then try again.</p>
      <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" onClick={() => void load()}><RefreshCw />Try again</button>
    </div>
  ) : null;

  return (
    <AppShell
      title={VIEW_TITLES[view]}
      titleIcon={<ViewIcon size={15} strokeWidth={1.75} aria-hidden />}
      sidebar={{
        view,
        onNavigate: navigate,
        projects,
        deploymentCount: deployed.length,
        onNewProject: () => openCreate(),
        onImport: () => setImportOpen(true),
        onSettings: () => setSettingsOpen(true),
        onFind: () => setFinderOpen(true),
      }}
      actions={view === "home" ? (
        <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => setImportOpen(true)}><FolderGit2 strokeWidth={1.75} />Import from GitHub</button>
      ) : (
        <>
          <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm dash-hide-narrow" onClick={() => setImportOpen(true)}><FolderGit2 strokeWidth={1.75} />Import</button>
          <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" onClick={() => openCreate()}><Plus strokeWidth={1.75} />New project</button>
        </>
      )}
    >
      {error && <p role="alert" className="dash-alert">{error}</p>}
      <div className="dash-view" key={view}>
        {view === "home" && (
          <div className="dash-home">
            <section className="dash-hero" aria-labelledby="dash-hero-title">
              <h2 id="dash-hero-title">What should we build?</h2>
              <p>Describe the app in a sentence or two. Shipyard sets up a starter, then the agent builds it while you watch the preview.</p>
              <PromptComposer
                ref={composer}
                value={draft}
                onChange={setDraft}
                onSubmit={() => openCreate({ prompt: draft.trim() })}
                suggestedStarter={suggestedTemplate ? { id: suggestedTemplate.id, name: suggestedTemplate.name } : undefined}
              />
            </section>

            <section className="dash-section" aria-labelledby="dash-recent-title">
              <header className="dash-section-head">
                <h2 id="dash-recent-title">Recent projects{!loading && !loadFailed && projects.length > 0 && <span className="dash-count">{projects.length}</span>}</h2>
                {projects.length > 5 && (
                  <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => navigate("projects")}>All projects<ArrowRight strokeWidth={1.75} /></button>
                )}
              </header>
              {listState ?? (projects.length === 0 ? (
                <div className="dash-empty-line">
                  <p>No projects yet. Describe one above, or start from a starter below.</p>
                </div>
              ) : (
                <ul className="dash-list">
                  {sorted.slice(0, 5).map((project) => <ProjectRow key={project.id} project={project} templateName={templateName(project.template)} />)}
                </ul>
              ))}
            </section>

            <section className="dash-section" aria-labelledby="dash-starters-title">
              <header className="dash-section-head">
                <h2 id="dash-starters-title">Start from a starter</h2>
                <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => navigate("starters")}>All starters<ArrowRight strokeWidth={1.75} /></button>
              </header>
              {templatesLoaded ? (
                <ul className="dash-starter-strip">{starters.slice(0, 4).map((item, index) => starterTile(item, "strip", index === 0))}</ul>
              ) : <StarterSkeletons size="strip" />}
            </section>
          </div>
        )}

        {view === "projects" && (
          <section aria-labelledby="dash-all-title" className="dash-full">
            <header className="dash-group">
              <h2 id="dash-all-title">All projects{!loading && !loadFailed && <span className="dash-count">{projects.length}</span>}</h2>
              <div className="dash-group-tools">
                <label className="dash-filter">
                  <Search size={13} strokeWidth={1.75} aria-hidden />
                  <span className="sr-only">Filter projects</span>
                  <input type="search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Filter by name or repository" />
                </label>
                <button type="button" className="shell-icon-btn" onClick={() => void load()} aria-label="Refresh projects" title="Refresh projects"><RefreshCw size={14} strokeWidth={1.75} /></button>
              </div>
            </header>
            {listState ?? (projects.length === 0 ? (
              <div className="dash-empty">
                <h3>No projects yet</h3>
                <p>A project is a starter’s source code, an agent chat and a live preview, kept together.</p>
                <div className="dash-empty-actions">
                  <button type="button" className="sy-btn sy-btn--primary sy-btn--sm" onClick={() => navigate("home")}>Describe a project</button>
                  <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => setImportOpen(true)}>Import from GitHub</button>
                </div>
              </div>
            ) : filtered.length === 0 ? (
              <div className="dash-empty">
                <h3>No project matches “{query}”</h3>
                <div className="dash-empty-actions"><button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => setQuery("")}>Clear filter</button></div>
              </div>
            ) : (
              <ul className="dash-list dash-list-full">
                {filtered.map((project) => <ProjectRow key={project.id} project={project} templateName={templateName(project.template)} />)}
              </ul>
            ))}
          </section>
        )}

        {view === "deployments" && (
          <section aria-labelledby="dash-deploy-title" className="dash-full dash-deploy-section">
            <header className="dash-group">
              <h2 id="dash-deploy-title">Live deployments{!loading && !loadFailed && <span className="dash-count">{deployed.length}</span>}</h2>
              <div className="dash-group-tools">
                <button type="button" className="shell-icon-btn" onClick={() => void load()} aria-label="Refresh deployments" title="Refresh deployments"><RefreshCw size={14} strokeWidth={1.75} /></button>
              </div>
            </header>
            {listState ?? (deployed.length ? (
              <ul className="dash-list dash-list-full">
                {deployed.map((project) => <ProjectRow key={project.id} project={project} templateName={templateName(project.template)} showUrl />)}
              </ul>
            ) : (
              <div className="dash-deploy-empty">
                <div className="dash-deploy-illustration"><FigureDeployment /></div>
                <div className="dash-empty dash-deploy-copy">
                  <h3>Nothing is live yet</h3>
                  <p>Open a Vite project and choose <strong>Publish</strong> to launch your site at <span className="sy-mono">project.ship-yard.page</span>.</p>
                  <div className="dash-empty-actions">
                    <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" onClick={() => (projects.length ? navigate("projects") : navigate("home"))}>
                      {projects.length ? "Open projects" : "Create a project"}<ArrowRight size={14} aria-hidden />
                    </button>
                  </div>
                </div>
              </div>
            ))}
          </section>
        )}

        {view === "starters" && (
          <section aria-labelledby="dash-lib-title" className="dash-full dash-library">
            <header className="dash-library-head">
              <h2 id="dash-lib-title">Starters</h2>
              <p>Choose a working React site or app and make it your own in the editor.</p>
            </header>
            <div className="dash-starter-filters">
              <label className="dash-starter-search">
                <Search size={16} aria-hidden="true" />
                <input className="sy-input" type="search" aria-label="Search starters" placeholder="Search starters" value={starterQuery} onChange={(event) => setStarterQuery(event.target.value)} />
              </label>
              {starterCategories.length > 0 && (
                <div className="dash-starter-category">
                  <SelectField id="starter-category" label="Starter category" placeholder="All categories"
                    value={starterCategory || "__all__"}
                    onChange={(value) => setStarterCategory(value === "__all__" ? "" : value)}
                    options={[{ value: "__all__", label: "All categories" }, ...starterCategories.map((category) => ({ value: category, label: category }))]} />
                </div>
              )}
              {!templatesLoaded && <span className="dash-starter-category dash-starter-skeleton-control" aria-hidden="true" />}
              <span className="dash-starter-count" role="status">{!templatesLoaded ? "Loading starters…" : `${matchingStarters.length} ${matchingStarters.length === 1 ? "starter" : "starters"}`}</span>
            </div>
            {!templatesLoaded ? <StarterSkeletons size="library" /> : matchingStarters.length > 0 ? (
              <ul className="dash-starter-grid">{matchingStarters.map((item, index) => starterTile(item, "library", index === 0))}</ul>
            ) : <p className="dash-state">No starters match your search.</p>}
          </section>
        )}
      </div>

      {previewStarter?.livePreviewUrl && (
        <StarterPreviewDialog
          name={previewStarter.name}
          stack={previewStarter.stack}
          url={previewStarter.livePreviewUrl}
          onClose={() => setPreviewStarter(null)}
          onUse={() => {
            setPreviewStarter(null);
            openCreate({ starter: previewStarter.id, fromPreview: true });
          }}
        />
      )}

      {creating && (
        <CreateProjectModal
          templates={templates}
          initialTemplate={creating.starter}
          fromPreview={creating.fromPreview}
          initialPrompt={creating.prompt}
          initialName={creating.name}
          onClose={(unsent) => {
            if (busy) return;
            if (creating.prompt && unsent) {
              setDraft(unsent);
              if (view !== "home") navigate("home");
              requestAnimationFrame(() => composer.current?.focus());
            }
            setCreating(null);
          }}
          onCreate={handleCreate}
          loading={busy}
          error={createError}
        />
      )}
      {importOpen && <GitHubRepositoryDialog purpose="import" onClose={closeImport} />}
      <CommandFinder open={finderOpen} onClose={() => setFinderOpen(false)} items={finderItems} />
      <SettingsPanel open={settingsOpen} onClose={() => setSettingsOpen(false)} onError={(err) => { if (!handleError(err)) setError(err instanceof Error ? err.message : "Settings could not be saved."); }} />
      <RateLimitToast error={rateLimitError} onDismiss={dismissRateLimit} />
    </AppShell>
  );
}
