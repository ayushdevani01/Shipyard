"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowLeft, ArrowRight, Check, ChevronRight, Loader2, X } from "lucide-react";
import { StarterArtwork } from "./StarterArtwork";
import type { Template } from "@/lib/types";

interface CreateProjectModalProps {
  templates: Template[];
  initialTemplate?: string;
  onClose: () => void;
  onCreate: (name: string, template: string, designPreset?: string) => Promise<void>;
  loading: boolean;
  error?: string | null;
}

export function CreateProjectModal({ templates, initialTemplate, onClose, onCreate, loading, error }: CreateProjectModalProps) {
  const initial = templates.find((item) => item.id === initialTemplate);
  const [templateId, setTemplateId] = useState(initial?.id || templates[0]?.id);
  const [step, setStep] = useState<"starter" | "details">(initial ? "details" : "starter");
  const [name, setName] = useState("");
  const [designPreset, setDesignPreset] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  const nameInput = useRef<HTMLInputElement>(null);
  const starterHeading = useRef<HTMLHeadingElement>(null);
  const selected = templates.find((item) => item.id === templateId);

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  useEffect(() => {
    if (step === "details") nameInput.current?.focus();
    else starterHeading.current?.focus();
  }, [step]);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!selected || loading) return;
    if (step === "starter") setStep("details");
    else if (name.trim()) await onCreate(name.trim(), selected.id, designPreset || undefined);
  }

  return (
    <dialog ref={dialog} className="dock-create" aria-labelledby="create-heading"
      onCancel={(event) => { event.preventDefault(); if (!loading) onClose(); }}>
      <form onSubmit={submit} aria-busy={loading}>
        <header className="dock-create-header">
          <div className="dock-create-kicker"><span>New project</span><ChevronRight size={12} /> Step {step === "starter" ? "1" : "2"} of 2</div>
          <button type="button" aria-label="Close new project" className="dock-icon-button" disabled={loading} onClick={onClose}><X size={17} /></button>
        </header>
        <div className="dock-create-body" key={step}>
          <h2 id="create-heading" tabIndex={-1} ref={starterHeading}>{step === "starter" ? "Choose a starter" : "Name your project"}</h2>
          <p>{step === "starter" ? "Start with a working stack. You can edit every file in the studio." : "Your starter opens in a studio with its own files, chat, and preview."}</p>
          {step === "starter" ? (
            <fieldset className="dock-picker">
              <legend className="sr-only">Starter template</legend>
              {templates.map((item) => (
                <label key={item.id} className="dock-picker-option" data-selected={templateId === item.id}>
                  <input type="radio" name="starter" value={item.id} checked={templateId === item.id} onChange={() => setTemplateId(item.id)} />
                  <StarterArtwork id={item.id} />
                  <span><strong>{item.name}</strong><small>{item.description}</small></span>
                  <span aria-hidden="true" className="dock-radio">{templateId === item.id && <Check size={11} strokeWidth={3} />}</span>
                </label>
              ))}
            </fieldset>
          ) : (
            <>
              <div className="dock-selected"><StarterArtwork id={templateId || ""} /><span><small>Starter template</small><strong>{selected?.name}</strong></span>
                <button type="button" disabled={loading} onClick={() => setStep("starter")}>Change</button>
              </div>
              <label className="dock-field" htmlFor="project-name">Project name
                <input id="project-name" ref={nameInput} required disabled={loading} value={name} onChange={(event) => setName(event.target.value)} placeholder="My first app" />
              </label>
              <label className="dock-field" htmlFor="design-preset">Design direction
                <select id="design-preset" value={designPreset} disabled={loading} onChange={(event) => setDesignPreset(event.target.value)}>
                  <option value="">Use the starter’s design</option>
                  <option value="stripe-inspired">Editorial SaaS · Stripe-inspired</option>
                  <option value="airbnb-inspired">Warm marketplace · Airbnb-inspired</option>
                </select>
              </label>
            </>
          )}
          {error && <p className="dock-form-error" role="alert">{error}</p>}
        </div>
        <footer className="dock-create-footer">
          <button type="button" className="dock-action secondary" disabled={loading} onClick={() => step === "starter" ? onClose() : setStep("starter")}>
            {step === "starter" ? "Cancel" : <><ArrowLeft size={14} />Back</>}
          </button>
          <button type="submit" className="dock-action primary" disabled={loading || !selected || (step === "details" && !name.trim())}>
            {loading ? <><Loader2 size={15} className="animate-spin" />Creating project…</> : <>{step === "starter" ? "Continue" : "Create project"}<ArrowRight size={15} /></>}
          </button>
        </footer>
      </form>
    </dialog>
  );
}
