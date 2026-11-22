import { Avatar, Style } from "@dicebear/core";
import lorelei from "@dicebear/styles/lorelei.json";
import notionists from "@dicebear/styles/notionists-neutral.json";
import croodles from "@dicebear/styles/croodles-neutral.json";
import loreleiNeutral from "@dicebear/styles/lorelei-neutral.json";
import identicon from "@dicebear/styles/identicon.json";
import bottts from "@dicebear/styles/bottts-neutral.json";
import critters from "@dicebear/styles/critters.json";
import funEmoji from "@dicebear/styles/fun-emoji.json";
import thumbs from "@dicebear/styles/thumbs.json";
import lineFace from "@dicebear/styles/line-face.json";
import type { AvatarStyle } from "@/lib/profile";

const definitions = {
  lorelei,
  "notionists-neutral": notionists,
  "croodles-neutral": croodles,
  "lorelei-neutral": loreleiNeutral,
  identicon,
  "bottts-neutral": bottts,
  critters,
  "fun-emoji": funEmoji,
  thumbs,
  "line-face": lineFace,
} satisfies Record<AvatarStyle, unknown>;

const styles = new Map<AvatarStyle, Style>();
const backgrounds = ["d8e6fc", "f5d7dc", "f6e2bc", "d4ebdd", "e7dcfa", "f3e0d9"];

export async function GET(
  _request: Request,
  { params }: { params: Promise<{ style: string; seed: string }> },
) {
  const { style, seed } = await params;
  if (!Object.hasOwn(definitions, style) || !/^[0-9a-f]{24}$/.test(seed)) {
    return new Response(null, { status: 404 });
  }
  const key = style as AvatarStyle;
  let definition = styles.get(key);
  if (!definition) {
    definition = new Style(definitions[key]);
    styles.set(key, definition);
  }
  const backgroundColor = backgrounds[parseInt(seed.slice(0, 2), 16) % backgrounds.length];
  const image = new Avatar(definition, { seed, size: 128, backgroundColor }).toString();
  return new Response(image, {
    headers: {
      "Content-Type": "image/svg+xml; charset=utf-8",
      "Cache-Control": "public, max-age=86400, s-maxage=604800",
      "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox",
      "X-Content-Type-Options": "nosniff",
    },
  });
}
