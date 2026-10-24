"use client";

import { useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import type { SettingsInput, SettingsStatus } from "@/lib/types";

interface SettingsPanelProps {
  open: boolean;
  onClose: () => void;
  onError: (err: unknown) => void;
}

type SecretField = keyof SettingsInput;

export function SettingsPanel({ open, onClose, onError }: SettingsPanelProps) {
  const [status, setStatus] = useState<SettingsStatus | null>(null);
  const [openaiKey, setOpenaiKey] = useState("");
  const [anthropicKey, setAnthropicKey] = useState("");
  const [claudeToken, setClaudeToken] = useState("");
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<SecretField | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reloadToken, setReloadToken] = useState(0);
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;

  const clearDrafts = () => {
    setOpenaiKey("");
    setAnthropicKey("");
    setClaudeToken("");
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
    if (claudeToken) body.claudeOAuth = claudeToken;
    if (!body.openai && !body.anthropic && !body.claudeOAuth) return;

    setSaving(true);
    try {
      const s = await api.updateSettings(body);
      setStatus(s);
      clearDrafts();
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
      if (field === "claudeOAuth") setClaudeToken("");
    } catch (err) {
      onErrorRef.current(err);
    } finally {
      setDeleting(null);
    }
  };

  if (!open) return null;

  const busy = saving || deleting !== null;
  const hasDraft = Boolean(openaiKey || anthropicKey || claudeToken);

  return (
    <div className="modal-overlay" onClick={onClose} role="presentation">
      <div
        className="modal settings-modal"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-labelledby="settings-title"
      >
        <h2 id="settings-title">API keys &amp; auth</h2>
        <p className="settings-desc">
          Keys are encrypted at rest (AES-256-GCM) and injected into your sandbox
          at runtime. Values are never shown again after save — only whether a
          key is present. GitHub repository access is managed separately through
          Import from GitHub and the project’s GitHub button.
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
            {status.hasClaudeOAuth && (
              <span className="status-chip">Claude OAuth ✓</span>
            )}
            {!status.hasOpenAIKey &&
              !status.hasAnthropicKey &&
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
            <label htmlFor="claude-token">Claude setup-token</label>
            <div className="settings-field-row">
              <input
                id="claude-token"
                type="password"
                value={claudeToken}
                onChange={(e) => setClaudeToken(e.target.value)}
                placeholder={
                  status?.hasClaudeOAuth
                    ? "•••••••• (saved)"
                    : "Paste output of: claude setup-token"
                }
                autoComplete="off"
                disabled={busy || loading}
              />
              {status?.hasClaudeOAuth && (
                <button
                  type="button"
                  className="btn-ghost btn-sm"
                  disabled={busy || loading}
                  onClick={() => void handleDelete("claudeOAuth")}
                >
                  {deleting === "claudeOAuth" ? "Removing…" : "Remove"}
                </button>
              )}
            </div>
            <p className="field-hint">
              Run <code>claude setup-token</code> locally and paste the token for
              Pro subscription auth. The value is masked and cleared after save.
            </p>
          </div>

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
      </div>
    </div>
  );
}
