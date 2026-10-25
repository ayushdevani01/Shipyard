"use client";

import { useEffect, useState } from "react";
import type { Template } from "@/lib/types";

interface CreateProjectModalProps {
  templates: Template[];
  open: boolean;
  onClose: () => void;
  onCreate: (name: string, template: string) => Promise<void>;
  loading?: boolean;
  error?: string | null;
}

const SEED_STATUS_MESSAGES = [
  "Seeding template…",
  "Copying starter files…",
] as const;

export function CreateProjectModal({
  templates,
  open,
  onClose,
  onCreate,
  loading,
  error,
}: CreateProjectModalProps) {
  const [name, setName] = useState("");
  const [template, setTemplate] = useState(
    templates[0]?.id ?? "nextjs-postgres",
  );
  const [seedStep, setSeedStep] = useState(0);

  useEffect(() => {
    if (!open) return;
    setName("");
    setTemplate(templates[0]?.id ?? "nextjs-postgres");
    // Reset form when the modal opens; ignore later templates refreshes.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- open-only reset
  }, [open]);

  useEffect(() => {
    if (!templates.some((t) => t.id === template) && templates[0]) {
      setTemplate(templates[0].id);
    }
  }, [templates, template]);

  useEffect(() => {
    if (!loading) {
      setSeedStep(0);
      return;
    }
    const id = window.setInterval(() => {
      setSeedStep((step) => (step + 1) % SEED_STATUS_MESSAGES.length);
    }, 2200);
    return () => window.clearInterval(id);
  }, [loading]);

  if (!open) return null;

  const hasTemplates = templates.length > 0;
  const seedStatus = SEED_STATUS_MESSAGES[seedStep];

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !hasTemplates || loading) return;
    await onCreate(name.trim(), template);
  };

  const handleClose = () => {
    if (loading) return;
    onClose();
  };

  return (
    <div className="modal-overlay" onClick={handleClose} role="presentation">
      <div
        className="modal"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-labelledby="create-project-title"
        aria-modal="true"
      >
        <h2 id="create-project-title">New project</h2>
        <form onSubmit={handleSubmit} aria-busy={loading || undefined}>
          <label htmlFor="project-name">Project name</label>
          <input
            id="project-name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="My todo app"
            required
            autoFocus
            disabled={loading}
          />

          <label htmlFor="template-pick" id="template-pick-label">
            Starter template
          </label>
          <p className="template-pick-intro" id="template-pick-desc">
            Choose a stack to seed into an isolated workspace. Shipyard copies the
            Next.js + Postgres starter—app scaffold, Drizzle schema, and config—into
            a fresh environment for your agent to build on.
          </p>

          <div
            className="template-grid"
            id="template-pick"
            role={hasTemplates ? "listbox" : undefined}
            aria-labelledby="template-pick-label"
            aria-describedby="template-pick-desc"
          >
            {hasTemplates ? (
              templates.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  role="option"
                  aria-selected={template === t.id}
                  className={`template-option ${template === t.id ? "selected" : ""}`}
                  onClick={() => setTemplate(t.id)}
                  disabled={loading}
                >
                  <strong>{t.name}</strong>
                  <span>{t.description}</span>
                  <div className="template-stack">
                    {(t.stack ?? []).map((s) => (
                      <span key={s} className="stack-tag">
                        {s}
                      </span>
                    ))}
                  </div>
                </button>
              ))
            ) : (
              <div className="template-empty" role="status">
                <strong>No templates available</strong>
                <p>
                  The starter catalog could not be loaded. Refresh the page or check
                  your connection—the Next.js + Postgres template should appear here
                  when the API is reachable.
                </p>
              </div>
            )}
          </div>

          {error ? (
            <div className="modal-error" role="alert">
              {error}
            </div>
          ) : null}

          {loading ? (
            <div
              className="seed-status-banner"
              aria-live="polite"
              aria-atomic="true"
            >
              <span className="seed-status-indicator" aria-hidden="true" />
              <div className="seed-status-copy">
                <strong>{seedStatus}</strong>
                <span>
                  Setting up your isolated workspace with the selected starter files.
                </span>
              </div>
            </div>
          ) : null}

          <div className="modal-actions">
            <button
              type="button"
              className="btn-ghost"
              onClick={handleClose}
              disabled={loading}
            >
              Cancel
            </button>
            <button
              type="submit"
              className="btn-primary"
              disabled={loading || !hasTemplates}
            >
              {loading ? "Creating…" : "Create project"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
