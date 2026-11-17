"use client";

import { useEffect, useState } from "react";
import Image from "next/image";
import type { Template } from "@/lib/types";

const starterPreview: Record<string, string> = {
  "react-vite": "/starters/blank.jpg",
  "react-landing": "/starters/landing.jpg",
  "react-portfolio": "/starters/portfolio.jpg",
  "react-dashboard": "/starters/dashboard.jpg",
};

interface CreateProjectModalProps {
  templates: Template[];
  open: boolean;
  onClose: () => void;
  onCreate: (name: string, template: string, designPreset?: string) => Promise<void>;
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
  const [designPreset, setDesignPreset] = useState("");

  useEffect(() => {
    if (!open) return;
    setName("");
    setTemplate(templates[0]?.id ?? "nextjs-postgres");
    setDesignPreset("");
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
    await onCreate(name.trim(), template, designPreset || undefined);
  };

  const handleClose = () => {
    if (loading) return;
    onClose();
  };

  return (
    <div className="modal-overlay" onClick={handleClose} role="presentation">
      <div
        className="modal starter-modal"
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
            Pick a blank workspace or start from a working design.
          </p>

          <div
            className="template-grid"
            id="template-pick"
            role="group"
            aria-labelledby="template-pick-label"
            aria-describedby="template-pick-desc"
          >
            {hasTemplates ? (
              templates.map((t) => (
                <label
                  key={t.id}
                  className={`template-option ${template === t.id ? "selected" : ""}`}
                >
                  <input type="radio" name="starter" value={t.id} checked={template === t.id} onChange={() => setTemplate(t.id)} disabled={loading} />
                  {starterPreview[t.id] && <Image src={starterPreview[t.id]} alt="" width={900} height={520} sizes="(max-width: 640px) 45vw, 280px" className="template-preview" unoptimized />}
                  <strong>{t.name}</strong>
                  <span>{t.description}</span>
                  <div className="template-stack">
                    {(t.stack ?? []).map((s) => (
                      <span key={s} className="stack-tag">
                        {s}
                      </span>
                    ))}
                  </div>
                </label>
              ))
            ) : (
              <div className="template-empty" role="status">
                <strong>No templates available</strong>
                <p>
                  Refresh to load the starter catalog.
                </p>
              </div>
            )}
          </div>

          <label htmlFor="design-preset">Design direction</label>
          <select id="design-preset" value={designPreset} onChange={(event) => setDesignPreset(event.target.value)} disabled={loading}>
            <option value="">Use the starter’s design</option>
            <option value="stripe-inspired">Editorial SaaS · Stripe-inspired</option>
            <option value="airbnb-inspired">Warm marketplace · Airbnb-inspired</option>
          </select>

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
