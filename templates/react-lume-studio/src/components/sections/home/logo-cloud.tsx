import { Aperture, Asterisk, Orbit, Waves } from "lucide-react";
import { useReducedMotion } from "motion/react";
import { InfiniteSlider } from "@/components/motion-primitives/infinite-slider";

const brands = [
  { name: "Framewell", icon: Aperture, style: "font-serif italic" },
  { name: "Northform", icon: Asterisk, style: "tracking-tight" },
  { name: "Fieldnote", icon: Orbit, style: "font-mono tracking-tight" },
  { name: "Tideworks", icon: Waves, style: "font-serif tracking-tight" },
];

export default function LogoCloud() {
  const reduceMotion = useReducedMotion();
  const marks = brands.map(({ name, icon: Icon, style }) => (
    <div key={name} className="flex items-center gap-2 whitespace-nowrap text-2xl font-semibold">
      <Icon aria-hidden="true" className="size-7" strokeWidth={1.5} />
      <span className={style}>{name}</span>
    </div>
  ));

  return (
    <section className="overflow-hidden py-16" aria-label="Sample client logos">
      <div className="mx-auto flex max-w-7xl flex-col items-center px-6 md:flex-row">
        <p className="hidden w-44 shrink-0 border-r pr-6 text-end text-sm xl:block">Sample client logos</p>
        <div className="w-full min-w-0 py-6">
          {reduceMotion ? (
            <div className="flex flex-wrap items-center justify-evenly gap-6">{marks}</div>
          ) : (
            <InfiniteSlider speedOnHover={20} speed={40} gap={80}>{marks}</InfiniteSlider>
          )}
        </div>
      </div>
    </section>
  );
}
