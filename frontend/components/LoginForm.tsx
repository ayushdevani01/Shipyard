"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type MouseEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Loader2 } from "lucide-react";
import { Wordmark } from "@/components/BrandMark";
import { useAuth } from "@/components/AuthProvider";
import { getApiBase } from "@/lib/api";
import { STARTER_INTENT_KEY, starterIntent } from "@/lib/starter-intent";
import { peekDraftPrompt } from "@/lib/prompt-handoff";
import { armEntrance, clearEntrance, prefersReducedMotion } from "@/lib/entrance";
import "./login.css";

/** GitHub's mark, used only on the GitHub sign-in button. */
function GitHubMark() {
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" fill="currentColor">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
    </svg>
  );
}

type Mode = "signin" | "signup";

const COPY: Record<Mode, { title: string; sub: string; cta: string; note: string; swapLead: string; swap: string }> = {
  signin: {
    title: "Sign in to Shipyard",
    sub: "Describe an app, watch the agent build it in a live preview, and publish the source to GitHub.",
    cta: "Continue with GitHub",
    note: "Signing in shares your GitHub name and avatar. Repository access is separate: you choose individual repositories later, when you import or publish.",
    swapLead: "New to Shipyard?",
    swap: "Create an account",
  },
  signup: {
    title: "Create your Shipyard account",
    sub: "Your account is your GitHub identity. There is no password to set and nothing to install.",
    cta: "Sign up with GitHub",
    note: "Signing up shares your GitHub name and avatar. Repository access is separate: you choose individual repositories later, when you import or publish.",
    swapLead: "Already have an account?",
    swap: "Sign in",
  },
};

/** How long the page takes to fade to black before handing off to GitHub. */
const EXIT_MS = 480;
/** How long the form dims before switching between sign in and sign up. */
const SWAP_MS = 170;

const plainClick = (event: MouseEvent) =>
  !event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;

/**
 * The motion piece beside the form: Shipyard's own interface drifting past on
 * tilted planes. Only loaded on wide screens; a still frame stands in when
 * the visitor prefers reduced motion.
 */
function SignInScene() {
  const [show, setShow] = useState<"none" | "video" | "still">("none");
  const [playing, setPlaying] = useState(false);

  useEffect(() => {
    const wide = window.matchMedia("(min-width: 901px)");
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setShow(!wide.matches ? "none" : calm.matches ? "still" : "video");
    update();
    wide.addEventListener("change", update);
    calm.addEventListener("change", update);
    return () => {
      wide.removeEventListener("change", update);
      calm.removeEventListener("change", update);
    };
  }, []);

  return (
    <div className="auth-scene" aria-hidden="true" data-playing={playing || undefined}>
      {show === "video" && (
        <video
          className="auth-video"
          src="/motion/sign-in.mp4"
          autoPlay
          muted
          loop
          playsInline
          preload="auto"
          disablePictureInPicture
          tabIndex={-1}
          onPlaying={() => setPlaying(true)}
        />
      )}
      {show === "still" && (
        <img className="auth-video" src="/motion/sign-in-poster.jpg" alt="" onLoad={() => setPlaying(true)} />
      )}
    </div>
  );
}

export function LoginForm() {
  const params = useSearchParams();
  const router = useRouter();
  const { token, ready } = useAuth();
  const starter = starterIntent(params.get("starter"));
  const authError = params.get("auth_error");
  const mode: Mode = params.get("mode") === "signup" ? "signup" : "signin";
  const copy = COPY[mode];
  const [draft, setDraft] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [swapping, setSwapping] = useState(false);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => setDraft(peekDraftPrompt()), []);

  // A sign-in that failed or was abandoned should not animate a later dashboard visit.
  useEffect(() => clearEntrance(), []);

  // The new form has mounted (it is keyed by mode); stop dimming.
  useEffect(() => setSwapping(false), [mode]);

  useEffect(() => {
    if (ready && token) {
      armEntrance();
      router.replace(starter ? `/dashboard?starter=${starter}` : "/dashboard");
    }
  }, [ready, token, router, starter]);

  // Coming back from GitHub with the back button restores this page from the
  // back/forward cache, still faded out. Bring it back.
  useEffect(() => {
    const onShow = (event: PageTransitionEvent) => {
      if (!event.persisted) return;
      window.clearTimeout(timer.current);
      setLeaving(false);
    };
    window.addEventListener("pageshow", onShow);
    return () => {
      window.removeEventListener("pageshow", onShow);
      window.clearTimeout(timer.current);
    };
  }, []);

  function rememberStarter() {
    try {
      if (starter) sessionStorage.setItem(STARTER_INTENT_KEY, starter);
      else sessionStorage.removeItem(STARTER_INTENT_KEY);
    } catch { /* GitHub sign-in also works with browser storage disabled. */ }
  }

  function continueWithGitHub(event: MouseEvent<HTMLAnchorElement>) {
    rememberStarter();
    armEntrance();
    if (!plainClick(event) || prefersReducedMotion()) return;
    event.preventDefault();
    if (leaving) return;
    const href = event.currentTarget.href;
    setLeaving(true);
    timer.current = window.setTimeout(() => window.location.assign(href), EXIT_MS);
  }

  const swapHref = (() => {
    const next = new URLSearchParams(params.toString());
    next.delete("auth_error");
    if (mode === "signin") next.set("mode", "signup");
    else next.delete("mode");
    const query = next.toString();
    return query ? `/login?${query}` : "/login";
  })();

  function swapMode(event: MouseEvent<HTMLAnchorElement>) {
    if (!plainClick(event)) return;
    event.preventDefault();
    if (swapping) return;
    if (prefersReducedMotion()) {
      router.replace(swapHref, { scroll: false });
      return;
    }
    setSwapping(true);
    timer.current = window.setTimeout(() => router.replace(swapHref, { scroll: false }), SWAP_MS);
  }

  const waiting = !ready || Boolean(token);

  return (
    <main className="auth" data-leaving={leaving || undefined}>
      <section className="auth-pane" aria-labelledby="sign-in-title">
        <header className="auth-top">
          <Link href="/" className="auth-brand" aria-label="Shipyard home"><Wordmark size={20} /></Link>
        </header>

        <div className="auth-form" key={mode} data-swapping={swapping || undefined}>
          <h1 id="sign-in-title">{copy.title}</h1>
          <p className="auth-sub">{copy.sub}</p>

          {draft && (
            <figure className="auth-draft">
              <figcaption>Your prompt is saved</figcaption>
              <blockquote>{draft}</blockquote>
              <p>You’ll pick a starter right after signing in.</p>
            </figure>
          )}

          {authError && <p className="auth-error" role="alert">{authError}</p>}

          <div className="auth-actions">
            {waiting ? (
              <p className="auth-wait" role="status"><Loader2 size={15} className="animate-spin" />{token ? "Opening your workspace…" : "Checking your session…"}</p>
            ) : (
              <a
                className="sy-btn sy-btn--primary sy-btn--lg auth-github"
                href={`${getApiBase()}/auth/github`}
                onClick={continueWithGitHub}
                aria-disabled={leaving || undefined}
              >
                {leaving ? <><Loader2 size={16} className="animate-spin" aria-hidden />Opening GitHub…</> : <><GitHubMark />{copy.cta}</>}
              </a>
            )}
          </div>

          <p className="auth-note">{copy.note}</p>

          <p className="auth-swap">
            {copy.swapLead} <Link href={swapHref} replace scroll={false} onClick={swapMode}>{copy.swap}</Link>
          </p>
        </div>

        <footer className="auth-foot">
          <Link href="/">Back to the homepage</Link>
        </footer>
      </section>
      <SignInScene />
    </main>
  );
}
