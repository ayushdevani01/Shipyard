"use client";

import { useEffect, useRef, useState } from "react";
import { Check, Shuffle, UserRound, X } from "lucide-react";
import { useAuth } from "./AuthProvider";
import { SelectField } from "./SelectField";
import { AVATAR_STYLES, avatarChoices, avatarUrl, type AvatarPreference, type AvatarStyle } from "@/lib/profile";
import "./dialog.css";
import "./profile-settings.css";

export function ProfileAvatar({ avatar, size }: { avatar?: AvatarPreference; size: number }) {
  return (
    <span className="profile-avatar" style={{ width: size, height: size }} aria-hidden="true">
      {avatar ? (
        // The avatar route renders a square, appropriately sized SVG.
        // eslint-disable-next-line @next/next/no-img-element
        <img src={avatarUrl(avatar)} alt="" width={size} height={size} />
      ) : <UserRound size={Math.round(size * 0.55)} strokeWidth={1.75} />}
    </span>
  );
}

const filterOptions = [{ value: "all", label: "All styles" }, ...AVATAR_STYLES];
const names = new Map(AVATAR_STYLES.map(({ value, label }) => [value, label]));

export function ProfileSettings({ onClose }: { onClose: () => void }) {
  const { login, demoMode, profile, saveAvatar } = useAuth();
  const dialog = useRef<HTMLDialogElement>(null);
  const [filter, setFilter] = useState<AvatarStyle | "all">("all");
  const [choices, setChoices] = useState(() => avatarChoices("all"));
  const [selected, setSelected] = useState<AvatarPreference>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  function changeStyle(value: string) {
    const style = AVATAR_STYLES.find((option) => option.value === value)?.value ?? "all";
    setFilter(style);
    setChoices(avatarChoices(style));
  }

  async function save() {
    if (!selected || saving) return;
    setSaving(true);
    setError("");
    try {
      await saveAvatar(selected);
      onClose();
    } catch {
      setError("Couldn’t save your avatar. Try again.");
      setSaving(false);
    }
  }

  return (
    <dialog
      className="dlg profile-dialog"
      ref={dialog}
      aria-labelledby="profile-heading"
      onCancel={(event) => { event.preventDefault(); if (!saving) onClose(); }}
    >
      <header className="dlg-head">
        <h2 className="dlg-title" id="profile-heading">Profile settings</h2>
        <button type="button" className="dlg-close" aria-label="Close profile settings" onClick={onClose} disabled={saving}>
          <X size={16} />
        </button>
      </header>
      <div className="dlg-body profile-body">
        <div className="profile-identity">
          <ProfileAvatar avatar={selected ?? profile?.avatar} size={54} />
          <div className="profile-identity-copy">
            <strong>{login || (demoMode ? "Local playground" : "Shipyard account")}</strong>
            <span>{selected ? "Avatar preview" : "Current avatar"}</span>
          </div>
        </div>

        <fieldset className="profile-picker" disabled={saving}>
          <legend>Choose an avatar</legend>
          <div className="profile-picker-controls">
            <SelectField id="profile-avatar-style" label="Avatar style" value={filter} onChange={changeStyle}
              options={filterOptions} placeholder="All styles" portalContainer={dialog} />
            <button type="button" className="sy-btn sy-btn--secondary sy-btn--sm" onClick={() => setChoices(avatarChoices(filter))}>
              <Shuffle size={15} aria-hidden /> Shuffle
            </button>
          </div>
          <div className="profile-avatar-grid">
            {choices.map((choice, index) => {
              const checked = choice.style === selected?.style && choice.seed === selected.seed;
              const name = names.get(choice.style);
              return (
                <label className="profile-avatar-tile" key={choice.seed}>
                  <input type="radio" className="sr-only" name="profile-avatar" checked={checked}
                    aria-label={filter === "all" ? `${name} avatar` : `${name} avatar ${index + 1}`}
                    onChange={() => { setSelected(choice); setError(""); }} />
                  <ProfileAvatar avatar={choice} size={42} />
                  <span className="profile-avatar-style">{name}</span>
                  {checked && <Check className="profile-avatar-check" size={13} aria-hidden />}
                </label>
              );
            })}
          </div>
        </fieldset>
        {error && <p className="dlg-alert" role="alert">{error}</p>}
      </div>
      <footer className="dlg-foot">
        <a className="profile-credits dlg-foot-left" href="/avatar-credits.txt" target="_blank" rel="noreferrer">Avatar credits</a>
        <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" onClick={onClose} disabled={saving}>Cancel</button>
        <button type="button" className="sy-btn sy-btn--primary sy-btn--sm" onClick={() => void save()} disabled={!selected || saving}>
          {saving ? "Saving…" : "Save avatar"}
        </button>
      </footer>
    </dialog>
  );
}
