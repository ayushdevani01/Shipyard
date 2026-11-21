"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowLeft, Check, Loader2, X } from "lucide-react";
import { StarterArtwork, StarterGlyph } from "./StarterArtwork";
import { SelectField } from "./SelectField";
import { MAX_PROMPT_LENGTH } from "@/lib/prompt-handoff";
import type { Template } from "@/lib/types";
import { matchesTemplate } from "@/lib/template-search";
import "./dialog.css";

export interface CreateProjectInput {
  name: string;
  template: string;
  designPreset?: string;
  firstPrompt?: string;
}

interface CreateProjectModalProps {
  templates: Template[];
  initialTemplate?: string;
  fromPreview?: boolean;
  /** Prompt carried over from the dashboard composer or the landing page. */
  initialPrompt?: string;
  initialName?: string;
  /** Receives the unsent first message, so the caller can keep the draft. */
  onClose: (draft?: string) => void;
  onCreate: (input: CreateProjectInput) => Promise<void>;
  loading: boolean;
  error?: string | null;
}

const stackLabel = (template?: Template) => template?.stack?.join(" + ") ?? "";

export function CreateProjectModal({
  templates, initialTemplate, fromPreview, initialPrompt, initialName, onClose, onCreate, loading, error,
}: CreateProjectModalProps) {
  const initial = templates.find((item) => item.id === initialTemplate);
  const [templateId, setTemplateId] = useState(initial?.id || templates[0]?.id);
  const [step, setStep] = useState<"starter" | "details">(initial || initialPrompt ? "details" : "starter");
  const [name, setName] = useState(initialName ?? "");
  const [prompt, setPrompt] = useState(initialPrompt ?? "");
  const [designPreset, setDesignPreset] = useState("");
  const [starterQuery, setStarterQuery] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  const startedOnBackdrop = useRef(false);
  const nameInput = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const selected = templates.find((item) => item.id === templateId);
  const matchingStarters = templates.filter((item) => matchesTemplate(item, starterQuery));
  const selectedMatchesSearch = matchingStarters.some((item) => item.id === templateId);
  const promptMode = Boolean(initialPrompt);

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  useEffect(() => {
    if (step === "details") {
      nameInput.current?.focus();
      nameInput.current?.select();
    } else heading.current?.focus();
  }, [step]);

  const close = () => { if (!loading) onClose(prompt.trim() || undefined); };

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!selected || loading) return;
    if (step === "starter") {
      if (selectedMatchesSearch) setStep("details");
    }
    else if (name.trim()) {
      await onCreate({
        name: name.trim(),
        template: selected.id,
        designPreset: designPreset || undefined,
        firstPrompt: prompt.trim() || undefined,
      });
    }
  }

  return (
    <dialog
      ref={dialog}
      className="dlg create-dialog"
      data-from-preview={fromPreview || undefined}
      aria-labelledby="create-heading"
      onCancel={(event) => { event.preventDefault(); close(); }}
      onPointerDown={(event) => { startedOnBackdrop.current = event.target === event.currentTarget; }}
      onClick={(event) => {
        if (startedOnBackdrop.current && event.target === event.currentTarget) close();
        startedOnBackdrop.current = false;
      }}
    >
      <form onSubmit={submit} aria-busy={loading} className="create-grid">
        <div className="create-main">
          <div className="create-top">
            <span className="create-crumb">New project</span>
            <button type="button" aria-label="Close new project" className="dlg-close" disabled={loading} onClick={close}>
              <X size={16} strokeWidth={1.75} />
            </button>
          </div>

          <div className="create-body" key={step}>
            <h2 id="create-heading" tabIndex={-1} ref={heading}>
              {step === "starter" ? "Choose a starter" : promptMode ? "Set up your project" : "Name your project"}
            </h2>
            <p className="create-sub">
              {step === "starter"
                ? "Every starter is working source code. You can change any file once the studio opens."
                : promptMode
                  ? "Shipyard picked a starter from your description. Check the details, then the agent starts on your prompt."
                  : "The studio opens with this starter's files, a chat with the agent and a live preview."}
            </p>

            {step === "starter" ? (
              <>
                {templates.length > 8 && (
                  <input className="sy-input create-starter-search" type="search" aria-label="Search starters" placeholder="Search starters" value={starterQuery} onChange={(event) => setStarterQuery(event.target.value)} />
                )}
                <fieldset className="create-starters">
                  <legend className="sr-only">Starter</legend>
                  {matchingStarters.map((item) => (
                    <label key={item.id} className="create-starter" data-selected={templateId === item.id}>
                      <input type="radio" name="starter" value={item.id} checked={templateId === item.id} onChange={() => setTemplateId(item.id)} />
                      <span className="create-starter-glyph"><StarterGlyph id={item.id} size={16} /></span>
                      <span className="create-starter-copy">
                        <strong>{item.name}</strong>
                        <small>{item.description}</small>
                      </span>
                      <span className="create-starter-check" aria-hidden="true">{templateId === item.id && <Check size={12} strokeWidth={2.5} />}</span>
                    </label>
                  ))}
                  {matchingStarters.length === 0 && <p role="status">No starters match your search.</p>}
                </fieldset>
              </>
            ) : (
              <div className="create-fields">
                <div className="create-chosen">
                  <span className="create-starter-glyph"><StarterGlyph id={templateId || ""} size={16} /></span>
                  <span className="create-starter-copy">
                    <small>Starter</small>
                    <strong>{selected?.name}</strong>
                  </span>
                  <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" disabled={loading} onClick={() => setStep("starter")}>Change</button>
                </div>

                <label className="sy-field" htmlFor="project-name">
                  Project name
                  <input id="project-name" ref={nameInput} className="sy-input" required disabled={loading} value={name} maxLength={80}
                    onChange={(event) => setName(event.target.value)} placeholder="Kiln & Clay" autoComplete="off" />
                </label>

                <label className="sy-field" htmlFor="first-prompt">
                  {promptMode ? "First message to the agent" : "First message to the agent (optional)"}
                  <textarea id="first-prompt" className="sy-input create-prompt" rows={promptMode ? 4 : 3} disabled={loading} value={prompt} maxLength={MAX_PROMPT_LENGTH}
                    onChange={(event) => setPrompt(event.target.value)}
                    placeholder="What should the agent build first? Leave empty to start with the starter as it is." />
                  <span className="sy-field-hint">Sent when the workspace is ready. You can watch every change in the preview.</span>
                </label>

                <label className="sy-field" htmlFor="design-preset">
                  Design direction
                  <SelectField id="design-preset" label="Design direction" value={designPreset} disabled={loading} onChange={setDesignPreset}
                    portalContainer={dialog} placeholder="Use the starter’s design"
                    options={[
                      { value: "", label: "Use the starter’s design" },
                      { value: "stripe-inspired", label: "Editorial SaaS, Stripe-inspired" },
                      { value: "airbnb-inspired", label: "Warm marketplace, Airbnb-inspired" },
                    ]} />
                  <span className="sy-field-hint">Copied into the project as DESIGN.md so the agent follows it. You can edit it later.</span>
                </label>
              </div>
            )}
            {error && <p className="create-error" role="alert">{error}</p>}
          </div>

          <div className="create-foot">
            <span className="create-dots" aria-label={`Step ${step === "starter" ? 1 : 2} of 2`}>
              <i data-on={step === "starter"} /><i data-on={step === "details"} />
            </span>
            <span className="create-foot-actions">
              <button type="button" className="sy-btn sy-btn--ghost" disabled={loading}
                onClick={() => (step === "starter" ? close() : setStep("starter"))}>
                {step === "starter" ? "Cancel" : <><ArrowLeft size={14} strokeWidth={1.75} />Back</>}
              </button>
              {step === "starter" ? (
                <button type="submit" className="sy-btn sy-btn--primary" disabled={loading || !selectedMatchesSearch}>Continue</button>
              ) : (
                <button type="submit" className="sy-btn sy-btn--brand" disabled={loading || !selected || !name.trim()}>
                  {loading ? <><Loader2 size={14} className="animate-spin" />Creating project…</> : "Create project"}
                </button>
              )}
            </span>
          </div>
        </div>

        <aside className="create-preview" aria-label={selected ? `${selected.name} starter preview` : undefined}>
          <figure className="create-window" key={templateId}>
            <div className="create-window-bar" aria-hidden="true"><i /><i /><i /><span>{selected?.name}</span></div>
            <StarterArtwork id={templateId || ""} name={selected?.name} hasPreview={selected?.hasPreview} priority />
          </figure>
          <dl className="create-facts">
            <div><dt>Stack</dt><dd>{stackLabel(selected)}</dd></div>
            <div><dt>Includes</dt><dd>{selected?.description}</dd></div>
          </dl>
        </aside>
      </form>
    </dialog>
  );
}
