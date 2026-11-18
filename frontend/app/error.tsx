"use client";

import { BrandMark } from "@/components/BrandMark";

export default function PageError({ reset }: { reset: () => void }) {
  return (
    <main className="route-notice">
      <BrandMark size={42} />
      <h1>This view couldn’t load.</h1>
      <p>Try opening it again.</p>
      <button type="button" onClick={reset}>Try again</button>
    </main>
  );
}
