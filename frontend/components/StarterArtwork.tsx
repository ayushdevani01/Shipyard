import Image from "next/image";
import { Database, FileCode2 } from "lucide-react";

const previews: Record<string, string> = {
  "react-vite": "/starters/blank.jpg",
  "react-landing": "/starters/landing.jpg",
  "react-portfolio": "/starters/portfolio.jpg",
  "react-dashboard": "/starters/dashboard.jpg",
};

export function StarterArtwork({ id }: { id: string }) {
  const preview = previews[id];
  if (preview) return <span className="starter-artwork"><Image src={preview} alt="" width={480} height={256} sizes="(max-width: 600px) 50vw, 240px" unoptimized /></span>;
  const Icon = id === "nextjs-postgres" ? Database : FileCode2;
  return <span className="starter-artwork starter-artwork-stack" aria-hidden="true"><i /><Icon size={31} strokeWidth={1.25} /><i /></span>;
}
