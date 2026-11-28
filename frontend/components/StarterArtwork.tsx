import Image from "next/image";
import { getApiBase } from "@/lib/api";
import "./starter-artwork.css";
import {
  Box, Database, FileCode2, GalleryVerticalEnd, LayoutDashboard, PanelTop, ShoppingBag, type LucideIcon,
} from "lucide-react";

interface StarterMeta {
  image?: string;
  alt: string;
  glyph: LucideIcon;
}

const STARTERS: Record<string, StarterMeta> = {
  "react-vite": { image: "/starters/blank.jpg", alt: "Blank React starter: one page with a hint to edit src/App.jsx", glyph: FileCode2 },
  "react-landing": { image: "/starters/landing.jpg", alt: "Freightline landing page with an interactive dispatch board", glyph: PanelTop },
  "react-portfolio": { image: "/starters/portfolio.jpg", alt: "Studio Vale portfolio with an index of case studies", glyph: GalleryVerticalEnd },
  "react-dashboard": { image: "/starters/dashboard.jpg", alt: "Freightline dispatch dashboard with orders grouped by status", glyph: LayoutDashboard },
  "react-clothing": { alt: "Aster & Thread clothing storefront with editorial photography and a shopping bag", glyph: ShoppingBag },
  "nextjs-postgres": { alt: "Next.js app connected to Postgres through Drizzle", glyph: Database },
};

export function starterMeta(id: string): StarterMeta {
  return STARTERS[id] ?? { alt: "Project source", glyph: Box };
}

/** Small monochrome icon for a starter, used in lists and the sidebar. */
export function StarterGlyph({ id, size = 16, className }: { id: string; size?: number; className?: string }) {
  const Icon = starterMeta(id).glyph;
  return <Icon size={size} strokeWidth={1.75} aria-hidden className={["starter-glyph", className].filter(Boolean).join(" ")} />;
}

/** A plain diagram of the Next.js + Postgres stack. It describes the starter; it is not a screenshot. */
function StackSchematic() {
  return (
    <svg viewBox="0 0 320 200" className="starter-schematic" role="img" aria-label="Diagram: a Next.js app talks to Postgres through Drizzle">
      <defs>
        <pattern id="starter-dots" width="12" height="12" patternUnits="userSpaceOnUse">
          <circle cx="1" cy="1" r=".8" fill="#2a2b30" />
        </pattern>
      </defs>
      <rect width="320" height="200" fill="url(#starter-dots)" />
      <g fill="none" strokeWidth="1.25">
        <path d="M108 100h34M178 100h34" stroke="#3a3b42" strokeDasharray="3 3" />
        <rect x="28" y="72" width="80" height="56" rx="7" fill="#141416" stroke="#3a3b42" />
        <rect x="142" y="80" width="36" height="40" rx="6" fill="#141416" stroke="#3a3b42" />
        <rect x="212" y="72" width="80" height="56" rx="7" fill="#141416" stroke="#7186f3" />
        <path d="M228 90c0-4 48-4 48 0v20c0 4-48 4-48 0z" stroke="#7186f3" />
        <path d="M228 90c0 4 48 4 48 0M228 100c0 4 48 4 48 0" stroke="#7186f3" />
        <path d="M44 88h48M44 98h32M44 108h40" stroke="#4a4b52" />
        <path d="M152 93h16M152 100h10M152 107h16" stroke="#4a4b52" />
      </g>
      <g fill="#8f9095" fontFamily="var(--font-sans)" fontSize="10" textAnchor="middle">
        <text x="68" y="146">Next.js app</text>
        <text x="160" y="138">Drizzle</text>
        <text x="252" y="146" fill="#a9b5fb">Postgres</text>
      </g>
    </svg>
  );
}

/** Preview of a starter: its real screenshot when one exists, otherwise an honest stack diagram. */
export function StarterArtwork({ id, priority, hasPreview, name }: { id: string; priority?: boolean; hasPreview?: boolean; name?: string }) {
  const meta = starterMeta(id);
  const image = hasPreview ? `${getApiBase()}/v1/templates/${encodeURIComponent(id)}/preview` : meta.image;
  if (image) {
    return (
      <span className="starter-artwork">
        <Image src={image} alt={hasPreview ? `${name ?? "Starter"} homepage preview` : meta.alt} width={900} height={520} sizes="(max-width: 700px) 90vw, 420px" loading={priority ? "eager" : "lazy"} unoptimized={hasPreview} />
      </span>
    );
  }
  if (id === "nextjs-postgres") {
    return <span className="starter-artwork starter-artwork-schematic"><StackSchematic /></span>;
  }
  const Icon = meta.glyph;
  return (
    <span className="starter-artwork starter-artwork-schematic" aria-hidden="true">
      <Icon size={28} strokeWidth={1.5} />
    </span>
  );
}
