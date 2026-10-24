import type { ElementContext } from "./types";

export const MAX_SELECTED_ELEMENTS = 10;

export function elementKey(element: ElementContext): string {
  return JSON.stringify([element.file, element.line, element.col, element.tag, element.text ?? ""]);
}

export function addElementSelection(current: ElementContext[], element: ElementContext): ElementContext[] {
  if (current.some((item) => elementKey(item) === elementKey(element)) || current.length >= MAX_SELECTED_ELEMENTS) return current;
  return [...current, element];
}

export function formatElementContext(ctx: ElementContext): string {
  return `${ctx.file}:${ctx.line} (${ctx.tag})`;
}

export function previewOrigin(url?: string): string | null {
  if (!url) return null;
  try {
    const parsed = new URL(url);
    if (
      !["http:", "https:"].includes(parsed.protocol) ||
      parsed.username ||
      parsed.password
    ) return null;
    return parsed.origin;
  } catch {
    return null;
  }
}

export function previewSource(url: string, parentOrigin: string): string | null {
  const origin = previewOrigin(url);
  if (!origin || previewOrigin(parentOrigin) !== parentOrigin || origin === parentOrigin)
    return null;
  const parsed = new URL(url);
  parsed.searchParams.set("parentOrigin", parentOrigin);
  return parsed.toString();
}

export function isPreviewMessage(
  event: Pick<MessageEvent, "source" | "origin">,
  source: MessageEventSource | null | undefined,
  url?: string,
): boolean {
  const origin = previewOrigin(url);
  return Boolean(source && origin && event.source === source && event.origin === origin);
}

export function previewPoint(
  clientX: number,
  clientY: number,
  rect: { left: number; top: number; width: number; height: number },
  viewport: { width: number; height: number },
): { x: number; y: number } | null {
  if (![clientX, clientY, rect.left, rect.top, rect.width, rect.height, viewport.width, viewport.height].every(Number.isFinite) ||
      rect.width <= 0 || rect.height <= 0 || viewport.width <= 0 || viewport.height <= 0) return null;
  const x = (clientX - rect.left) * viewport.width / rect.width;
  const y = (clientY - rect.top) * viewport.height / rect.height;
  return x >= 0 && y >= 0 && x < viewport.width && y < viewport.height ? { x, y } : null;
}

export function parseElementClick(data: unknown): ElementContext | null {
  if (!data || typeof data !== "object" || Array.isArray(data)) return null;
  const outer = data as Record<string, unknown>;
  if (outer.type !== "shipyard:element_click") return null;
  const nested = outer.payload;
  const body =
    nested && typeof nested === "object" && !Array.isArray(nested)
      ? (nested as Record<string, unknown>)
      : outer;
  const file =
    typeof body.file === "string" ? body.file.trim().replace(/\\/g, "/") : "";
  if (
    !file ||
    file.length > 1024 ||
    /(^\/|:|(^|\/)\.{1,2}(\/|$)|\/\/|[\r\n\0])/.test(file)
  )
    return null;
  if (
    ![body.line, body.col].every(
      (value) => typeof value === "number" || (typeof value === "string" && /^\d+$/.test(value)),
    )
  ) return null;
  const line = typeof body.line === "number" ? body.line : Number(body.line);
  const col = typeof body.col === "number" ? body.col : Number(body.col);
  if (
    !Number.isSafeInteger(line) ||
    !Number.isSafeInteger(col) ||
    line < 1 ||
    col < 1
  )
    return null;
  const tag = body.tag;
  if (typeof tag !== "string" || !/^[a-zA-Z][a-zA-Z0-9-]{0,63}$/.test(tag))
    return null;
  return {
    file,
    line,
    col,
    tag: tag.toLowerCase(),
    ...(typeof body.text === "string" ? { text: body.text.slice(0, 500) } : {}),
  };
}
