"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { AppShell } from "@/components/AppShell";
import { CreateProjectModal } from "@/components/CreateProjectModal";
import { ProjectCard } from "@/components/ProjectCard";
import { GitHubRepositoryDialog } from "@/components/GitHubRepositoryDialog";
import {
  RateLimitToast,
  useRateLimitHandler,
} from "@/components/RateLimitToast";
import { SettingsPanel } from "@/components/SettingsPanel";
import { useAuth } from "@/components/AuthProvider";
import { api } from "@/lib/api";
import { ApiError, type Project, type Template } from "@/lib/types";

const FALLBACK_TEMPLATES: Template[] = [
  {
    id: "nextjs-postgres",
    name: "Next.js + Postgres",
    description:
      "Next 16 starter with Postgres, Drizzle ORM, and Tailwind — seeded into your workspace on create.",
    stack: ["Next 16", "Postgres", "Drizzle"],
  },
];

export default function DashboardPage() {
  const { token, ready, disconnect } = useAuth();
  const router = useRouter();
  const { rateLimitError, dismissRateLimit, handleError } =
    useRateLimitHandler();

  const [projects, setProjects] = useState<Project[]>([]);
  const [templates, setTemplates] = useState<Template[]>(FALLBACK_TEMPLATES);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [loadFailed, setLoadFailed] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);

  useEffect(() => {
    const query = new URLSearchParams(window.location.search);
    if (query.has("github_connected") || query.has("github_error"))
      setImportOpen(true);
  }, []);

  useEffect(() => {
    if (ready && !token) {
      router.replace("/");
    }
  }, [ready, token, router]);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    setLoadFailed(false);
    try {
      const [projRes, tmplRes] = await Promise.all([
        api.listProjects(),
        api.listTemplates().catch(() => ({ templates: FALLBACK_TEMPLATES })),
      ]);
      setProjects(projRes.projects ?? []);
      setTemplates(
        tmplRes.templates?.length ? tmplRes.templates : FALLBACK_TEMPLATES,
      );
    } catch (err) {
      setLoadFailed(true);
      if (
        err instanceof ApiError &&
        (err.status === 401 || err.status === 403)
      ) {
        disconnect();
        router.replace(
          `/?auth_error=${encodeURIComponent(
            "Your session expired. Continue with GitHub to sign in again.",
          )}`,
        );
        return;
      }
      if (!handleError(err)) {
        setError(err instanceof Error ? err.message : "Failed to load");
      }
    } finally {
      setLoading(false);
    }
  }, [handleError, disconnect, router]);

  useEffect(() => {
    if (token) void load();
  }, [token, load]);

  const handleCreate = async (name: string, template: string, designPreset?: string) => {
    setCreating(true);
    setCreateError(null);
    try {
      const project = await api.createProject({ name, template, designPreset });
      setModalOpen(false);
      setCreateError(null);
      router.push(`/projects/${project.id}`);
    } catch (err) {
      if (!handleError(err)) {
        setCreateError(err instanceof Error ? err.message : "Create failed");
      }
    } finally {
      setCreating(false);
    }
  };

  const openCreateModal = () => {
    setCreateError(null);
    setModalOpen(true);
  };

  if (!ready || !token) {
    return <div className="loading-screen">Loading…</div>;
  }

  return (
    <AppShell
      title="Projects"
      actions={
        <>
          <button
            type="button"
            className="btn-ghost btn-sm"
            onClick={() => setImportOpen(true)}
          >
            Import from GitHub
          </button>
          <button
            type="button"
            className="btn-ghost btn-sm"
            onClick={() => setSettingsOpen(true)}
          >
            Settings
          </button>
          <button
            type="button"
            className="btn-primary btn-sm"
            onClick={openCreateModal}
          >
            New project
          </button>
        </>
      }
    >
      {error && <div className="error-banner">{error}</div>}

      <section className="templates-section">
        <div className="templates-section-header">
          <h2 className="section-title">Starter templates</h2>
          <p className="templates-section-lead">
            Choose a template when you create a project — Shipyard seeds a
            ready-to-run stack into your workspace.
          </p>
        </div>
        <div className="templates-row">
          {templates.map((t) => (
            <div key={t.id} className="template-card">
              <div className="template-card-header">
                <h3>{t.name}</h3>
                <span className="seed-status">Ready to seed</span>
              </div>
              <p>{t.description}</p>
              <div className="template-stack">
                {(t.stack ?? []).map((s) => (
                  <span key={s} className="stack-tag">
                    {s}
                  </span>
                ))}
              </div>
            </div>
          ))}
        </div>
      </section>

      <section>
        <div className="dashboard-header">
          <h1>Your projects</h1>
          <button
            type="button"
            className="btn-ghost btn-sm"
            onClick={() => void load()}
          >
            Refresh
          </button>
        </div>

        {loading ? (
          <div className="empty-state seed-status-loading">
            Preparing workspace…
          </div>
        ) : loadFailed && projects.length === 0 ? (
          <div className="empty-state" role="alert">
            <p>Couldn’t load projects.</p>
            <button
              type="button"
              className="btn-primary"
              style={{ marginTop: "1rem" }}
              onClick={() => void load()}
            >
              Retry
            </button>
          </div>
        ) : projects.length === 0 ? (
          <div className="empty-state">
            <p>No projects yet.</p>
            <button
              type="button"
              className="btn-primary"
              style={{ marginTop: "1rem" }}
              onClick={openCreateModal}
            >
              Create your first project
            </button>
          </div>
        ) : (
          <div className="projects-grid">
            {projects.map((p) => (
              <ProjectCard key={p.id} project={p} />
            ))}
          </div>
        )}
      </section>

      <CreateProjectModal
        templates={templates}
        open={modalOpen}
        onClose={() => {
          if (creating) return;
          setModalOpen(false);
          setCreateError(null);
        }}
        onCreate={handleCreate}
        loading={creating}
        error={createError}
      />

      {importOpen && (
        <GitHubRepositoryDialog
          purpose="import"
          onClose={() => setImportOpen(false)}
        />
      )}

      <SettingsPanel
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        onError={(err) => {
          if (!handleError(err)) {
            setError(err instanceof Error ? err.message : "Settings error");
          }
        }}
      />

      <RateLimitToast error={rateLimitError} onDismiss={dismissRateLimit} />
    </AppShell>
  );
}
