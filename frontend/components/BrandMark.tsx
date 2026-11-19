import type { CSSProperties } from "react";

/** The Shipyard bow: two hull strakes split at the waterline. */
export const BOW_TOP = "M2 5H22C21.70 6.96 20.89 9.08 19.64 11.10H2Z";
export const BOW_HULL = "M2 12.90H18.39C16.36 15.51 13.56 17.78 10.20 19.00H2Z";

/**
 * Decorative mark. Its adjoining wordmark or button supplies the accessible name.
 * `tone="brand"` paints the hull below the waterline in Shipyard blue.
 */
export function BrandMark({
  size = 20,
  tone = "mono",
  className,
  style,
}: {
  size?: number;
  tone?: "mono" | "brand";
  className?: string;
  style?: CSSProperties;
}) {
  return (
    <svg
      aria-hidden="true"
      focusable="false"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      className={["shipyard-mark", className].filter(Boolean).join(" ")}
      style={style}
    >
      <path d={BOW_TOP} fill="currentColor" />
      <path d={BOW_HULL} fill={tone === "brand" ? "var(--brand)" : "currentColor"} />
    </svg>
  );
}

/** Mark + name, used wherever the product names itself. */
export function Wordmark({ size = 20, tone = "brand", className }: { size?: number; tone?: "mono" | "brand"; className?: string }) {
  return (
    <span className={["shipyard-wordmark", className].filter(Boolean).join(" ")} style={{ "--wm-size": `${size}px` } as CSSProperties}>
      <BrandMark size={size} tone={tone} />
      <span>Shipyard</span>
    </span>
  );
}
