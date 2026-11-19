"use client";

import { useEffect, useRef, useState } from "react";
import { KeyRound, Loader2, X } from "lucide-react";
import { api } from "@/lib/api";
import type { SettingsInput, SettingsStatus } from "@/lib/types";
import "./dialog.css";

interface SettingsPanelProps {
  open: boolean;
  onClose: () => void;
  onError: (err: unknown) => void;
  onKeysChanged?: () => void;
}

type SecretField = keyof SettingsInput;

export function SettingsPanel({ open, onClose, onError, onKeysChanged }: SettingsPanelProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [status, setStatus] = useState<SettingsStatus | null>(null);
  const [openaiKey, setOpenaiKey] = useState("");
  const [anthropicKey, setAnthropicKey] = useState("");
  const [geminiKey, setGeminiKey] = useState("");
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<SecretField | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reloadToken, setReloadToken] = useState(0);
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;

  useEffect(() => {
    if (!open) return;
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, [open]);

  const clearDrafts = () => {
    setOpenaiKey("");
    setAnthropicKey("");
    setGeminiKey("");
  };

  useEffect(() => {
    if (!open) {
      clearDrafts();
      setLoadError(null);
      setDeleting(null);
      return;
    }

    let cancelled = false;
    setLoading(true);
    setLoadError(null);

    void (async () => {
      try {
        const s = await api.getSettings();
        if (cancelled) return;
        setStatus(s);
      } catch (err) {
        if (cancelled) return;
        setStatus(null);
        setLoadError(err instanceof Error ? err.message : "Saved keys couldn’t load.");
        onErrorRef.current(err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [open, reloadToken]);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    const body: SettingsInput = {};
    if (openaiKey) body.openai = openaiKey;
    if (anthropicKey) body.anthropic = anthropicKey;
    if (geminiKey) body.gemini = geminiKey;
    if (!Object.keys(body).length) return;

    setSaving(true);
    try {
      const s = await api.updateSettings(body);
      setStatus(s);
      clearDrafts();
      onKeysChanged?.();
    } catch (err) {
      onErrorRef.current(err);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (field: SecretField) => {
    setDeleting(field);
    try {
      const s = await api.updateSettings({ [field]: "" });
      setStatus(s);
      if (field === "openai") setOpenaiKey("");
      if (field === "anthropic") setAnthropicKey("");
      if (field === "gemini") setGeminiKey("");
      onKeysChanged?.();
    } catch (err) {
      onErrorRef.current(err);
    } finally {
      setDeleting(null);
    }
  };

  if (!open) return null;

  const busy = saving || deleting !== null;
  const hasDraft = Boolean(openaiKey || anthropicKey || geminiKey);
  const disabled = busy || loading;

  const keyField = (
    field: "openai" | "anthropic" | "gemini",
    label: string,
    saved: boolean | undefined,
    value: string,
    setValue: (value: string) => void,
    placeholder: string,
    hint?: string,
  ) => (
    <div className="dlg-key">
      <div className="dlg-key-head">
        <label htmlFor={`${field}-key`}>{label}</label>
        {saved && <span className="sy-chip" data-tone="ok"><span className="sy-dot" data-tone="ok" />Saved</span>}
      </div>
      <div className="dlg-key-row">
        <input
          id={`${field}-key`}
          className="sy-input"
          type="password"
          aria-describedby={hint ? `${field}-key-hint` : undefined}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          placeholder={saved ? "Saved. Paste a new key to replace it." : placeholder}
          autoComplete="off"
          spellCheck={false}
          disabled={disabled}
        />
        {saved && (
          <button type="button" className="sy-btn sy-btn--danger" disabled={disabled} onClick={() => void handleDelete(field)}>
            {deleting === field ? "Removing…" : "Remove"}
          </button>
        )}
      </div>
      {hint && <p id={`${field}-key-hint`} className="sy-field-hint">{hint}</p>}
    </div>
  );

  return (
    <dialog
      ref={dialog}
      className="dlg dlg-settings"
      aria-labelledby="settings-title"
      aria-describedby="settings-desc"
      onCancel={(event) => { event.preventDefault(); onClose(); }}
      onClick={(event) => {
        if (event.target !== event.currentTarget) return;
        const bounds = event.currentTarget.getBoundingClientRect();
        if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) onClose();
      }}
    >
      <form onSubmit={handleSave}>
        <header className="dlg-head">
          <span className="dlg-icon"><KeyRound size={16} strokeWidth={1.75} /></span>
          <div>
            <h2 id="settings-title" className="dlg-title">Model keys</h2>
            <p id="settings-desc" className="dlg-desc">Use your own provider account for agent chat. Keys are encrypted and never shown again. Provider charges may apply.</p>
          </div>
          <button type="button" className="dlg-close" aria-label="Close model keys" onClick={onClose}><X size={16} strokeWidth={1.75} /></button>
        </header>

        <div className="dlg-body">
          {loading && <p className="dlg-status" role="status"><Loader2 size={14} className="animate-spin" />Loading saved keys…</p>}

          {loadError && !loading && (
            <div className="dlg-alert" role="alert">
              <p>{loadError}</p>
              <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={() => setReloadToken((n) => n + 1)}>Retry</button>
            </div>
          )}

          {!loading && !loadError && status && !status.hasOpenAIKey && !status.hasAnthropicKey && !status.hasGeminiKey && !status.hasClaudeOAuth && (
            <p className="dlg-note">No keys saved. Chat uses the free models OpenCode offers until you add one.</p>
          )}

          <div className="dlg-keys">
            {keyField("openai", "OpenAI", status?.hasOpenAIKey, openaiKey, setOpenaiKey, "sk-…", "API usage is billed by OpenAI, separately from ChatGPT Plus.")}
            {keyField("anthropic", "Anthropic", status?.hasAnthropicKey, anthropicKey, setAnthropicKey, "sk-ant-…")}
            {keyField("gemini", "Google Gemini", status?.hasGeminiKey, geminiKey, setGeminiKey, "Paste a Gemini API key")}
            {status?.hasClaudeOAuth && (
              <div className="dlg-key">
                <div className="dlg-key-head">
                  <span className="dlg-key-legacy">Legacy Claude setup-token</span>
                  <span className="sy-chip" data-tone="ok"><span className="sy-dot" data-tone="ok" />Saved</span>
                </div>
                <div className="dlg-key-row">
                  <p className="dlg-key-note">Saved from an earlier version of Shipyard.</p>
                  <button type="button" className="sy-btn sy-btn--danger" disabled={disabled} onClick={() => void handleDelete("claudeOAuth")}>
                    {deleting === "claudeOAuth" ? "Removing…" : "Remove"}
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>

        <footer className="dlg-foot">
          <button type="button" className="sy-btn sy-btn--ghost" onClick={onClose}>Close</button>
          <button type="submit" className="sy-btn sy-btn--primary" disabled={disabled || !hasDraft}>
            {saving ? <><Loader2 size={14} className="animate-spin" />Saving…</> : "Save keys"}
          </button>
        </footer>
      </form>
    </dialog>
  );
}
