import type { CSSProperties } from "react";

/** Decorative mark. Its adjoining wordmark or button supplies the name. */
export function BrandMark({ size = 26, className }: { size?: number; className?: string }) {
  const style: CSSProperties = { width: size, height: size };
  return <span aria-hidden="true" className={["shipyard-mark", className].filter(Boolean).join(" ")} style={style} />;
}
