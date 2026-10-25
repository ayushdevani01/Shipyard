"use client";

import { Suspense, useEffect } from "react";
import { useRouter } from "next/navigation";
import { LoginForm } from "@/components/LoginForm";
import { useAuth } from "@/components/AuthProvider";

export default function HomePage() {
  const { token, ready } = useAuth();
  const router = useRouter();

  useEffect(() => {
    if (ready && token) {
      router.replace("/dashboard");
    }
  }, [ready, token, router]);

  if (!ready) {
    return <div className="loading-screen">Loading…</div>;
  }

  if (token) {
    return <div className="loading-screen">Redirecting…</div>;
  }

  return (
    <div className="login-page">
      <Suspense fallback={<div className="loading-screen">Loading…</div>}>
        <LoginForm />
      </Suspense>
    </div>
  );
}
