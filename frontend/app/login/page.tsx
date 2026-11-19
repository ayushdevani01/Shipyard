import { Suspense } from "react";
import { LoginForm } from "@/components/LoginForm";

export const metadata = { title: "Sign in" };

export default function LoginPage() {
  return <Suspense fallback={<main className="loading-screen" role="status">Checking your session…</main>}><LoginForm /></Suspense>;
}
