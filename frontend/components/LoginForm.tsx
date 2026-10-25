"use client";

import { useSearchParams } from "next/navigation";
import { getApiBase } from "@/lib/api";

export function LoginForm() {
  const params = useSearchParams();
  return (
    <div className="login-card">
      <header className="login-header">
        <div className="logo-mark" aria-hidden="true">
          ⚓
        </div>
        <span className="eyebrow">YOUR NEXT IDEA, RUNNING</span>
        <h1>
          Build something
          <br />
          worth shipping.
        </h1>
        <p className="login-sub">
          Describe your app. Watch it take shape.
          <br />
          Make it yours, one conversation at a time.
        </p>
      </header>
      {params.get("auth_error") && (
        <p className="login-error" role="alert">
          {params.get("auth_error")}
        </p>
      )}
      <a className="btn-github" href={`${getApiBase()}/auth/github`}>
        Continue with GitHub <span aria-hidden="true">↗</span>
      </a>
      <p className="login-hint">
        One account for your projects, conversations, and code.
      </p>
      <div className="login-features">
        <span>Live previews</span>
        <span>Click to edit</span>
        <span>Your code, always</span>
      </div>
    </div>
  );
}
