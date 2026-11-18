"use client";

import { useEffect, useRef, useState } from "react";
import { KeyRound, X } from "lucide-react";
import { api } from "@/lib/api";
import type { SettingsInput, SettingsStatus } from "@/lib/types";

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
        setLoadError(
          err instanceof Error ? err.message : "Failed to load settings",
        );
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

  return (
    <dialog ref={dialog} className="modal settings-modal"
      aria-labelledby="settings-title"
      onCancel={(event) => { event.preventDefault(); onClose(); }}
      onClick={(event) => {
        if (event.target !== event.currentTarget) return;
        const bounds = event.currentTarget.getBoundingClientRect();
        if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) onClose();
      }}>
        <header className="settings-heading">
          <span className="settings-key-icon"><KeyRound size={17} /></span>
          <button type="button" className="settings-dismiss" aria-label="Close settings" onClick={onClose}><X size={17} /></button>
        </header>
        <h2 id="settings-title">Model connections</h2>
        <p className="settings-desc">
          Connect your provider account to use its models in chat. Shipyard encrypts saved keys. Provider charges may apply.
        </p>

        {loading && (
          <p className="settings-loading" role="status">
            Loading saved keys…
          </p>
        )}

        {loadError && !loading && (
          <div className="settings-error" role="alert">
            <p>{loadError}</p>
            <button
              type="button"
              className="btn-ghost btn-sm"
              onClick={() => setReloadToken((n) => n + 1)}
            >
              Retry
            </button>
          </div>
        )}

        {!loading && !loadError && status && (
          <div className="settings-status">
            {status.hasOpenAIKey && <span className="status-chip">OpenAI ✓</span>}
            {status.hasAnthropicKey && (
              <span className="status-chip">Anthropic ✓</span>
            )}
            {status.hasGeminiKey && <span className="status-chip">Gemini ✓</span>}
            {status.hasClaudeOAuth && (
              <span className="status-chip">Claude OAuth ✓</span>
            )}
            {!status.hasOpenAIKey &&
              !status.hasAnthropicKey &&
              !status.hasGeminiKey &&
              !status.hasClaudeOAuth && (
                <span className="status-chip muted">No keys saved</span>
              )}
          </div>
        )}

        <form onSubmit={handleSave}>
          <div className="settings-field">
            <label htmlFor="openai-key">OpenAI API key</label>
            <div className="settings-field-row">
              <input
                id="openai-key"
                type="password"
                aria-describedby="openai-key-hint"
                value={openaiKey}
                onChange={(e) => setOpenaiKey(e.target.value)}
                placeholder={
                  status?.hasOpenAIKey ? "•••••••• (saved)" : "sk-…"
                }
                autoComplete="off"
                disabled={busy || loading}
              />
              {status?.hasOpenAIKey && (
                <button
                  type="button"
                  className="btn-ghost btn-sm"
                  disabled={busy || loading}
                  onClick={() => void handleDelete("openai")}
                >
                  {deleting === "openai" ? "Removing…" : "Remove"}
                </button>
              )}
            </div>
            <p id="openai-key-hint" className="field-hint">
              OpenAI API usage is billed separately from ChatGPT Plus.
            </p>
          </div>

          <div className="settings-field">
            <label htmlFor="anthropic-key">Anthropic API key</label>
            <div className="settings-field-row">
              <input
                id="anthropic-key"
                type="password"
                value={anthropicKey}
                onChange={(e) => setAnthropicKey(e.target.value)}
                placeholder={
                  status?.hasAnthropicKey ? "•••••••• (saved)" : "sk-ant-…"
                }
                autoComplete="off"
                disabled={busy || loading}
              />
              {status?.hasAnthropicKey && (
                <button
                  type="button"
                  className="btn-ghost btn-sm"
                  disabled={busy || loading}
                  onClick={() => void handleDelete("anthropic")}
                >
                  {deleting === "anthropic" ? "Removing…" : "Remove"}
                </button>
              )}
            </div>
          </div>

          <div className="settings-field">
            <label htmlFor="gemini-key">Google Gemini API key</label>
            <div className="settings-field-row">
              <input
                id="gemini-key"
                type="password"
                value={geminiKey}
                onChange={(e) => setGeminiKey(e.target.value)}
                placeholder={status?.hasGeminiKey ? "•••••••• (saved)" : "Paste Gemini API key"}
                autoComplete="off"
                disabled={busy || loading}
              />
              {status?.hasGeminiKey && (
                <button type="button" className="btn-ghost btn-sm" disabled={busy || loading} onClick={() => void handleDelete("gemini")}>
                  {deleting === "gemini" ? "Removing…" : "Remove"}
                </button>
              )}
            </div>
          </div>

          {status?.hasClaudeOAuth && (
            <div className="settings-field">
              <div className="settings-field-row">
                <span>Saved legacy Claude setup-token</span>
                <button
                  type="button"
                  className="btn-ghost btn-sm"
                  disabled={busy || loading}
                  onClick={() => void handleDelete("claudeOAuth")}
                >
                  {deleting === "claudeOAuth" ? "Removing…" : "Remove"}
                </button>
              </div>
            </div>
          )}

          <div className="modal-actions">
            <button type="button" className="btn-ghost" onClick={onClose}>
              Close
            </button>
            <button
              type="submit"
              className="btn-primary"
              disabled={busy || loading || !hasDraft}
            >
              {saving ? "Saving…" : "Save settings"}
            </button>
          </div>
        </form>
    </dialog>
  );
}
