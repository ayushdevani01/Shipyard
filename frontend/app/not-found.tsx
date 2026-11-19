import Link from "next/link";
import { BrandMark } from "@/components/BrandMark";
import "./route-notice.css";

export default function NotFound() {
  return (
    <main className="shell-notice">
      <BrandMark size={28} tone="brand" />
      <h1>There’s no page at this address</h1>
      <p>It may have moved, or the link has a typo. Projects live under your dashboard.</p>
      <div className="shell-notice-actions">
        <Link className="sy-btn sy-btn--primary" href="/dashboard">Go to projects</Link>
        <Link className="sy-btn sy-btn--ghost" href="/">Shipyard home</Link>
      </div>
    </main>
  );
}
