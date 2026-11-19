import { Suspense } from "react";
import type { Metadata } from "next";
import { LoginForm } from "@/components/LoginForm";

export async function generateMetadata({ searchParams }: { searchParams: Promise<{ mode?: string | string[] }> }): Promise<Metadata> {
  const { mode } = await searchParams;
  return { title: mode === "signup" ? "Create your account" : "Sign in" };
}

export default function LoginPage() {
  return <Suspense fallback={<main className="loading-screen" role="status">Checking your session…</main>}><LoginForm /></Suspense>;
}
