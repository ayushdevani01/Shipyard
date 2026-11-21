import type { ComponentProps } from "react";

export function StarterImage({ src, ...props }: ComponentProps<"img"> & { src: string; alt: string }) {
  return <img loading="lazy" decoding="async" {...props} src={import.meta.env.BASE_URL + src.replace(/^\//, "")} />;
}
