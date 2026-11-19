"use client";

import Link from "next/link";
import { BrandMark } from "@/components/BrandMark";
import "./route-notice.css";

export default function PageError({ reset }: { reset: () => void }) {
  return (
    <main className="shell-notice">
      <BrandMark size={28} tone="brand" />
      <h1>This view didn’t load</h1>
      <p>Something failed while rendering it. Your projects and files are unaffected. Try loading it again.</p>
      <div className="shell-notice-actions">
        <button type="button" className="sy-btn sy-btn--primary" onClick={reset}>Try again</button>
        <Link className="sy-btn sy-btn--ghost" href="/dashboard">Go to projects</Link>
      </div>
    </main>
  );
}
