export const AVATAR_STYLES = [
  { value: "lorelei", label: "Lorelei" },
  { value: "notionists-neutral", label: "Notionists Neutral" },
  { value: "croodles-neutral", label: "Croodles Neutral" },
  { value: "lorelei-neutral", label: "Lorelei Neutral" },
  { value: "identicon", label: "Identicon" },
  { value: "bottts-neutral", label: "Bottts Neutral" },
  { value: "critters", label: "Critters" },
  { value: "fun-emoji", label: "Fun Emoji" },
  { value: "thumbs", label: "Thumbs" },
  { value: "line-face", label: "Line Face" },
] as const;

export type AvatarStyle = (typeof AVATAR_STYLES)[number]["value"];
export type AvatarPreference = { style: AvatarStyle; seed: string };
export type Profile = { avatar: AvatarPreference };

export function avatarUrl(avatar: AvatarPreference) {
  return `/avatars/${encodeURIComponent(avatar.style)}/${encodeURIComponent(avatar.seed)}`;
}

export function avatarChoices(style: AvatarStyle | "all"): AvatarPreference[] {
  const available = AVATAR_STYLES.map((option) => option.value);
  return Array.from({ length: 6 }, () => {
    const selected = style === "all"
      ? available.splice(Math.floor(Math.random() * available.length), 1)[0]
      : style;
    const seed = [...crypto.getRandomValues(new Uint8Array(12))]
      .map((byte) => byte.toString(16).padStart(2, "0")).join("");
    return { style: selected, seed };
  });
}
