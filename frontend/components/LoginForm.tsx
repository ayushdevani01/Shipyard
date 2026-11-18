"use client";

import Link from "next/link";
import { useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { ArrowLeft, ArrowRight, GitBranch } from "lucide-react";
import { BrandMark } from "@/components/BrandMark";
import { useAuth } from "@/components/AuthProvider";
import { CanvasDrawing } from "@/components/CanvasDrawing";
import { getApiBase } from "@/lib/api";
import { STARTER_INTENT_KEY, starterIntent } from "@/lib/starter-intent";
import "./login.css";

export function LoginForm() {
  const params = useSearchParams();
  const router = useRouter();
  const { token, ready } = useAuth();
  const starter = starterIntent(params.get("starter"));
  const authError = params.get("auth_error");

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

  return (
    <main className="dock-login">
      <nav className="dock-login-nav" aria-label="Shipyard">
        <Link className="dock-brand" href="/"><BrandMark size={28} />Shipyard</Link>
        <Link className="dock-login-back" href="/"><ArrowLeft size={14} /> Home</Link>
      </nav>
      <div className="dock-login-content">
        <section aria-labelledby="sign-in-title" className="dock-login-form">
          <p className="dock-login-overline">Workspace access</p>
          <h1 id="sign-in-title">Sign in to<br />Shipyard<span>.</span></h1>
          <p className="dock-login-sub">Pick up an existing project or give your next idea a place to run.</p>
          {authError && <p className="dock-login-error" role="alert">{authError}</p>}
          {!ready || token ? (
            <div className="dock-login-wait" role="status"><i />{token ? "Opening your workspace…" : "Checking your session…"}</div>
          ) : (
            <a className="dock-login-cta" href={`${getApiBase()}/auth/github`} onClick={rememberStarter}>
              <GitBranch size={17} /> Continue with GitHub <ArrowRight size={16} />
            </a>
          )}
          <p className="dock-login-note">You choose which repositories to connect after signing in.</p>
        </section>
        <figure className="dock-login-figure" aria-hidden="true">
          <CanvasDrawing />
          <figcaption><span className="dock-drawing-tick" /> Source <i /> Preview <i /> GitHub</figcaption>
        </figure>
      </div>
    </main>
  );
}
