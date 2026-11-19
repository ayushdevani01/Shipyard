/**
 * Carries a prompt across the create-to-preview flow:
 *   landing / dashboard prompt  →  (sign in)  →  create project  →  first agent turn.
 * Everything lives in sessionStorage for the current tab only, and every call
 * tolerates storage being unavailable.
 */

const DRAFT_KEY = "shipyard.draft-prompt.v1";
const FIRST_PREFIX = "shipyard.first-prompt.v1:";
export const MAX_PROMPT_LENGTH = 4000;

function clean(text: string | null | undefined): string | null {
  const value = (text ?? "").trim().slice(0, MAX_PROMPT_LENGTH);
  return value ? value : null;
}

function read(key: string): string | null {
  try {
    return clean(sessionStorage.getItem(key));
  } catch {
    return null;
  }
}

function write(key: string, value: string | null) {
  try {
    if (value) sessionStorage.setItem(key, value);
    else sessionStorage.removeItem(key);
  } catch {
    /* Storage is optional; the flow still works without the handoff. */
  }
}

/** Remember what someone typed before they have a project (e.g. on the landing page). */
export function saveDraftPrompt(text: string) {
  write(DRAFT_KEY, clean(text));
}

/** Read the pending draft without consuming it. */
export function peekDraftPrompt(): string | null {
  return read(DRAFT_KEY);
}

/** Read and clear the pending draft. */
export function takeDraftPrompt(): string | null {
  const value = read(DRAFT_KEY);
  write(DRAFT_KEY, null);
  return value;
}

/** Queue the first message for a project that is being created. */
export function setFirstPrompt(projectId: string, text: string) {
  write(FIRST_PREFIX + projectId, clean(text));
}

/** Read a project's queued first message without consuming it (safe under StrictMode double renders). */
export function peekFirstPrompt(projectId: string): string | null {
  return read(FIRST_PREFIX + projectId);
}

/** Forget a project's queued first message, e.g. after it was sent. */
export function clearFirstPrompt(projectId: string) {
  write(FIRST_PREFIX + projectId, null);
}

/** Read and clear a project's queued first message. */
export function takeFirstPrompt(projectId: string): string | null {
  const value = read(FIRST_PREFIX + projectId);
  write(FIRST_PREFIX + projectId, null);
  return value;
}

/** Forget a pending landing-page draft. */
export function clearDraftPrompt() {
  write(DRAFT_KEY, null);
}

const STARTER_HINTS: [RegExp, string][] = [
  [/\b(postgres|database|sql|drizzle|next\.?js|auth|accounts?|crud|api routes?)\b/i, "nextjs-postgres"],
  [/\b(dashboard|admin|analytics|metrics|kpis?|tracker|inventory|orders|dispatch|crm|table)\b/i, "react-dashboard"],
  [/\b(portfolio|case stud(y|ies)|resume|cv|personal site|photograph(y|er)|studio|gallery)\b/i, "react-portfolio"],
  [/\b(landing|homepage|home page|marketing|saas|launch|waitlist|pricing|product page)\b/i, "react-landing"],
];

/** Pick the starter that best matches a prompt, limited to the ones the API offers. */
export function suggestStarter(prompt: string, available: string[]): string | undefined {
  for (const [pattern, id] of STARTER_HINTS) {
    if (pattern.test(prompt) && available.includes(id)) return id;
  }
  if (available.includes("react-vite")) return "react-vite";
  return available[0];
}

const FILLER = new Set([
  "a", "an", "the", "build", "make", "create", "me", "for", "my", "our", "with", "and", "of", "to", "that",
  "please", "can", "you", "i", "want", "need", "simple", "new", "app", "website", "site", "page", "web",
]);

/** A short, editable project name derived from the prompt ("Build a portfolio for Studio Vale" → "Studio Vale portfolio"). */
export function projectNameFromPrompt(prompt: string): string {
  const quoted = /["“']([^"”']{2,40})["”']/.exec(prompt)?.[1];
  if (quoted) return quoted.trim();
  const named = /\bfor\s+([A-Z][\w&.-]*(?:\s+[A-Z][\w&.-]*){0,3})/.exec(prompt)?.[1];
  const words = prompt
    .replace(/[^\p{L}\p{N}\s-]/gu, " ")
    .split(/\s+/)
    .filter((word) => word && !FILLER.has(word.toLowerCase()));
  if (named) {
    const kind = words.find((word) => /^(portfolio|dashboard|landing|blog|store|shop|tracker|journal)$/i.test(word));
    return kind ? `${named} ${kind.toLowerCase()}` : named;
  }
  const name = words.slice(0, 3).join(" ");
  return name ? name.charAt(0).toUpperCase() + name.slice(1) : "Untitled project";
}
