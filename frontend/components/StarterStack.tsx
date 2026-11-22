import { AudioLines, Box, Code2, Frame, Waves } from "lucide-react";
import "./starter-stack.css";

// Brand artwork from Simple Icons (https://github.com/simple-icons/simple-icons).
const logos: Record<string, string> = {
  React: "react",
  Vite: "vite",
  "Three.js": "threedotjs",
  GSAP: "gsap",
  "Next.js": "nextdotjs",
  Postgres: "postgresql",
  Drizzle: "drizzle",
  TypeScript: "typescript",
  HTML: "html5",
  WebGL: "webgl",
};

const platformIcons: Record<string, typeof Box> = {
  Canvas: Frame,
  Motion: Waves,
  "Web Audio": AudioLines,
};

export function StarterStack({ stack }: { stack?: string[] }) {
  if (!stack?.length) return null;
  return (
    <ul className="starter-stack" aria-label="Technology stack">
      {stack.map((technology) => {
        const logo = logos[technology];
        const Icon = platformIcons[technology] ?? Code2;
        return (
          <li key={technology} className="starter-stack-icon" title={technology}>
            {logo ? (
              // Small, local SVGs are already sized appropriately for these badges.
              // eslint-disable-next-line @next/next/no-img-element
              <img src={`/stack/${logo}.svg`} alt={technology} width={16} height={16} loading="lazy" />
            ) : (
              <Icon size={16} role="img" aria-label={technology} />
            )}
          </li>
        );
      })}
    </ul>
  );
}
