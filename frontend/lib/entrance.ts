/**
 * One-shot signal for entering the dashboard after sign-in or from the landing page.
 *
 * The sign-in page arms it right before handing off to GitHub. The API sends
 * the browser straight back to /dashboard in the same tab, so sessionStorage
 * survives the round trip. The app shell consumes it once and plays its
 * entrance. Landing-page dashboard actions arm the same signal.
 */

const KEY = "shipyard.entrance.v1";
const MAX_AGE_MS = 15 * 60 * 1000;

export function armEntrance() {
  try {
    sessionStorage.setItem(KEY, String(Date.now()));
  } catch {
    /* Storage is optional; the dashboard just opens without the entrance. */
  }
}

/** True when a fresh sign-in is waiting to be welcomed. Does not consume it. */
export function peekEntrance(): boolean {
  try {
    const armed = Number(sessionStorage.getItem(KEY));
    return Number.isFinite(armed) && armed > 0 && Date.now() - armed < MAX_AGE_MS;
  } catch {
    return false;
  }
}

export function clearEntrance() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    /* Nothing to clear. */
  }
}

export function prefersReducedMotion(): boolean {
  return typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches === true;
}
