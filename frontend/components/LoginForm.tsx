"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { ChevronDown, CloudUpload, FolderGit2, Home, LayoutGrid, Loader2 } from "lucide-react";
import { BrandMark, Wordmark } from "@/components/BrandMark";
import { useAuth } from "@/components/AuthProvider";
import { StarterGlyph } from "@/components/StarterArtwork";
import { getApiBase } from "@/lib/api";
import { STARTER_INTENT_KEY, starterIntent } from "@/lib/starter-intent";
import { peekDraftPrompt } from "@/lib/prompt-handoff";
import "./login.css";

/** GitHub's mark, used only on the GitHub sign-in button. */
function GitHubMark() {
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" fill="currentColor">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
    </svg>
  );
}

const SCENE_RECENT = [
  { name: "Studio Vale", template: "react-portfolio" },
  { name: "Freightline dispatch", template: "react-dashboard" },
  { name: "Harbor notes", template: "nextjs-postgres" },
  { name: "Tidewater launch page", template: "react-landing" },
];

/** A dim, tilted view of Shipyard's own sidebar. Decorative only. */
function SidebarScene() {
  return (
    <div className="auth-scene" aria-hidden="true">
      <div className="auth-plane">
        <div className="auth-plane-head"><BrandMark size={44} tone="brand" />Shipyard<ChevronDown size={30} strokeWidth={1.75} /></div>
        <div className="auth-plane-item" data-current="true"><Home size={40} strokeWidth={1.75} />Home</div>
        <div className="auth-plane-item"><LayoutGrid size={40} strokeWidth={1.75} />Projects<span>4</span></div>
        <div className="auth-plane-item"><CloudUpload size={40} strokeWidth={1.75} />Deployments</div>
        <div className="auth-plane-item"><FolderGit2 size={40} strokeWidth={1.75} />Starters</div>
        <div className="auth-plane-group">Recent</div>
        {SCENE_RECENT.map((item) => (
          <div key={item.name} className="auth-plane-item auth-plane-recent"><StarterGlyph id={item.template} size={36} />{item.name}</div>
        ))}
      </div>
    </div>
  );
}

export function LoginForm() {
  const params = useSearchParams();
  const router = useRouter();
  const { token, ready } = useAuth();
  const starter = starterIntent(params.get("starter"));
  const authError = params.get("auth_error");
  const [draft, setDraft] = useState<string | null>(null);

  useEffect(() => setDraft(peekDraftPrompt()), []);

  useEffect(() => {
    if (ready && token) {
      router.replace(starter ? `/dashboard?starter=${starter}` : "/dashboard");
    }
  }, [ready, token, router, starter]);

  function rememberStarter() {
    try {
      if (starter) sessionStorage.setItem(STARTER_INTENT_KEY, starter);
      else sessionStorage.removeItem(STARTER_INTENT_KEY);
    } catch { /* GitHub sign-in also works with browser storage disabled. */ }
  }

  const waiting = !ready || Boolean(token);

  return (
    <main className="auth">
      <section className="auth-pane" aria-labelledby="sign-in-title">
        <header className="auth-top">
          <Link href="/" className="auth-brand" aria-label="Shipyard home"><Wordmark size={20} /></Link>
        </header>

        <div className="auth-form">
          <h1 id="sign-in-title">Sign in to Shipyard</h1>
          <p className="auth-sub">Describe an app, watch the agent build it in a live preview, and publish the source to GitHub.</p>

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
              <a className="sy-btn sy-btn--primary sy-btn--lg auth-github" href={`${getApiBase()}/auth/github`} onClick={rememberStarter}>
                <GitHubMark />Continue with GitHub
              </a>
            )}
          </div>

          <p className="auth-note">Signing in shares your GitHub name and avatar. Repository access is separate: you choose individual repositories later, when you import or publish.</p>
        </div>

        <footer className="auth-foot">
          <Link href="/">Back to the homepage</Link>
        </footer>
      </section>
      <SidebarScene />
    </main>
  );
}
