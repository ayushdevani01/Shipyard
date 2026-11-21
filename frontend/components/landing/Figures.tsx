/**
 * Blueprint figures for the landing page. Every shape is projected from 3D
 * coordinates with one isometric helper, so planes and leader lines stay aligned.
 */
import type { ReactNode, SVGProps } from "react";

type P3 = [number, number, number];
const COS = Math.cos(Math.PI / 6);
const SIN = 0.5;

function iso([x, y, z]: P3): [number, number] {
  return [(x - y) * COS, (x + y) * SIN - z];
}
function pts(list: P3[]) {
  return list.map((p) => iso(p).map((n) => n.toFixed(1)).join(",")).join(" ");
}

type ShapeProps = Omit<SVGProps<SVGPolygonElement>, "points" | "x" | "y" | "z" | "d" | "w" | "h" | "r" | "cx" | "cy">;

/** A horizontal rectangle at height z. */
function Plane({ x, y, z, w, d, ...rest }: { x: number; y: number; z: number; w: number; d: number } & ShapeProps) {
  return <polygon points={pts([[x, y, z], [x + w, y, z], [x + w, y + d, z], [x, y + d, z]])} {...rest} />;
}

/** A prism: top plus the two faces that point at the viewer. */
function Box({ x, y, z, w, d, h, tone = "plain" }: { x: number; y: number; z: number; w: number; d: number; h: number; tone?: "plain" | "brand" }) {
  const cls = tone === "brand" ? "fig-brand" : "fig-solid";
  return (
    <g className={cls}>
      <polygon className="fig-side-a" points={pts([[x, y + d, z], [x + w, y + d, z], [x + w, y + d, z + h], [x, y + d, z + h]])} />
      <polygon className="fig-side-b" points={pts([[x + w, y, z], [x + w, y + d, z], [x + w, y + d, z + h], [x + w, y, z + h]])} />
      <polygon className="fig-top" points={pts([[x, y, z + h], [x + w, y, z + h], [x + w, y + d, z + h], [x, y + d, z + h]])} />
    </g>
  );
}

function Line({ a, b, ...rest }: { a: P3; b: P3 } & SVGProps<SVGLineElement>) {
  const [x1, y1] = iso(a);
  const [x2, y2] = iso(b);
  return <line x1={x1} y1={y1} x2={x2} y2={y2} {...rest} />;
}

/** A circle lying flat at height z, sampled so it projects exactly. */
function Disc({ cx, cy, z, r, ...rest }: { cx: number; cy: number; z: number; r: number } & ShapeProps) {
  const ring: P3[] = Array.from({ length: 48 }, (_, i) => {
    const a = (i / 48) * Math.PI * 2;
    return [cx + Math.cos(a) * r, cy + Math.sin(a) * r, z];
  });
  return <polygon points={pts(ring)} {...rest} />;
}

/** Side wall of a puck between two heights (left and right silhouette edges plus the lower arc). */
function PuckSide({ cx, cy, z, r, h, className }: { cx: number; cy: number; z: number; r: number; h: number; className?: string }) {
  // Silhouette points sit where the projected tangent is vertical: angle 45° and 225° in xy.
  const front: P3[] = [];
  for (let i = 0; i <= 24; i++) {
    const a = Math.PI / 4 - (i / 24) * Math.PI; // sweep through the front half
    front.push([cx + Math.cos(a + Math.PI / 2) * r, cy + Math.sin(a + Math.PI / 2) * r, z]);
  }
  const top = front.map(([x, y]) => [x, y, z + h] as P3).reverse();
  return <polygon className={className} points={pts([...front, ...top])} />;
}

/** Mono annotation with a short leader. `at` is the 3D anchor, `dx/dy` the label offset in screen px. */
function Note({ at, dx, dy, children, align = "start" }: { at: P3; dx: number; dy: number; children: ReactNode; align?: "start" | "end" }) {
  const [x, y] = iso(at);
  const tx = x + dx;
  const ty = y + dy;
  return (
    <g className="fig-note">
      <circle cx={x} cy={y} r={1.8} />
      <polyline points={`${x},${y} ${tx - (align === "start" ? 6 : -6)},${ty} ${tx},${ty}`} />
      <text x={tx + (align === "start" ? 6 : -6)} y={ty + 3.2} textAnchor={align === "start" ? "start" : "end"}>
        {children}
      </text>
    </g>
  );
}

/** Every figure renders at this many CSS pixels per drawing unit, so labels and strokes match across figures. */
const FIG_SCALE = 1.04;

function Frame({ viewBox, label, children, className, width = Number(viewBox.split(" ")[2]) * FIG_SCALE }: { viewBox: string; label: string; children: ReactNode; className?: string; width?: number }) {
  return (
    <svg className={["fig", className].filter(Boolean).join(" ")} viewBox={viewBox} style={{ width }} role="img" aria-label={label}>
      {children}
    </svg>
  );
}

/** FIG. 01: a prompt drives edits to specific files in the project. */
export function FigureAgent() {
  // A 5 × 3 grid of square file tiles: one tile size, one gutter, one margin.
  const T = 36;
  const G = 10;
  const M = 14;
  const COLS = 5;
  const ROWS = 3;
  const W = M * 2 + COLS * T + (COLS - 1) * G;
  const D = M * 2 + ROWS * T + (ROWS - 1) * G;
  const at = (i: number) => M + i * (T + G);
  const EDIT: [number, number] = [3, 0];
  const NEW: [number, number] = [1, 1];
  const centre = ([c, r]: [number, number]): [number, number] => [at(c) + T / 2, at(r) + T / 2];
  // The prompt card floats over both changed files, so each trace drops straight down.
  const Z = 100;
  const card = { x: 44, y: 8, w: 160, d: 96 };
  const drops = [centre(EDIT), centre(NEW)];
  const tiles: { c: number; r: number }[] = [];
  for (let r = 0; r < ROWS; r++) for (let c = 0; c < COLS; c++) tiles.push({ c, r });
  const kind = (c: number, r: number) =>
    c === EDIT[0] && r === EDIT[1] ? "fig-tile fig-tile-edit" : c === NEW[0] && r === NEW[1] ? "fig-tile fig-tile-new" : "fig-tile";
  return (
    <Frame viewBox="-201 -88 521 304" label="A prompt in the conversation leads to an edit in src/App.jsx and a new CaseStudy.jsx file">
      <g className="fig-layer fig-layer-base">
        <Plane x={0} y={0} z={0} w={W} d={D} className="fig-plate" />
        {tiles.map(({ c, r }) => (
          <Plane key={`${c}-${r}`} x={at(c)} y={at(r)} z={0} w={T} d={T} className={kind(c, r)} />
        ))}
        {drops.map(([x, y]) => (
          <Line key={`${x}-${y}`} a={[x, y, 0]} b={[x, y, Z + 14]} className="fig-dash" />
        ))}
      </g>
      <g className="fig-layer fig-layer-float">
        <Plane x={card.x} y={card.y} z={Z} w={card.w} d={card.d} className="fig-plate fig-plate-float" />
        {[22, 38, 54].map((dy, i) => (
          <Line key={dy} a={[card.x + 18, card.y + dy, Z]} b={[card.x + card.w - [40, 18, 70][i], card.y + dy, Z]} className="fig-ink" />
        ))}
        <Plane x={card.x + card.w - 34} y={card.y + card.d - 30} z={Z} w={16} d={16} className="fig-key" />
      </g>
      <Note at={[card.x + card.w, card.y, Z]} dx={36} dy={-14}>prompt</Note>
      <Note at={[at(EDIT[0]) + T, at(EDIT[1]), 0]} dx={36} dy={12}>src/App.jsx +24 −6</Note>
      <Note at={[at(NEW[0]), at(NEW[1]) + T, 0]} dx={-36} dy={14} align="end">CaseStudy.jsx, new</Note>
    </Frame>
  );
}

/** FIG. 02: the element picker. The selected element in the page is traced down to its source line. */
export function FigurePicker() {
  const W = 230;
  const D = 150;
  const page = 92;
  const pick = 176;
  const code = [12, 24, 36, 48, 60, 72, 84, 96, 108, 120, 132];
  return (
    <Frame viewBox="-167 -190 478 394" label="Exploded view: the picker layer outlines a heading in the rendered page, traced down to line 18 of src/App.jsx">
      <g className="fig-layer fig-layer-base">
        <Plane x={0} y={0} z={0} w={W} d={D} className="fig-plate" />
        {code.map((y, i) => (
          <Line key={y} a={[16 + (i % 3) * 10, y, 0]} b={[W - 24 - ((i * 37) % 70), y, 0]} className="fig-ink" />
        ))}
        <Plane x={10} y={55} z={0} w={W - 20} d={10} className="fig-hl" />
      </g>
      <g className="fig-layer fig-layer-mid">
        <Plane x={0} y={0} z={page} w={W} d={D} className="fig-plate fig-plate-page" />
        <Line a={[14, 14, page]} b={[64, 14, page]} className="fig-ink" />
        <Line a={[150, 14, page]} b={[214, 14, page]} className="fig-ink" />
        <Plane x={14} y={28} z={page} w={120} d={30} className="fig-block" />
        <Plane x={14} y={72} z={page} w={96} d={62} className="fig-block fig-block-quiet" />
        <Plane x={120} y={72} z={page} w={96} d={62} className="fig-block fig-block-quiet" />
      </g>
      <g className="fig-layer fig-layer-top">
        <Plane x={0} y={0} z={pick} w={W} d={D} className="fig-plate fig-plate-ghost" />
        <Plane x={10} y={24} z={pick} w={128} d={38} className="fig-select" />
      </g>
      <Line a={[10, 62, pick]} b={[10, 62, 0]} className="fig-trace" />
      <Line a={[138, 62, pick]} b={[138, 62, 0]} className="fig-trace" />
      <Line a={[138, 24, pick]} b={[138, 24, page]} className="fig-trace" />
      <Note at={[138, 24, pick]} dx={86} dy={-22}>picker</Note>
      <Note at={[W, 40, page]} dx={44} dy={0}>rendered page</Note>
      <Note at={[W - 10, 62, 0]} dx={40} dy={16}>src/App.jsx:18</Note>
      <Note at={[0, 120, page]} dx={-30} dy={18} align="end">h1</Note>
    </Frame>
  );
}

/** FIG. 03: checkpoints stacked under the working copy; one is being restored. */
export function FigureCheckpoints() {
  const layers = [0, 16, 32, 48, 64];
  return (
    <Frame viewBox="-94 -87 310 221" label="A stack of saved checkpoints under the current files, with one checkpoint selected for restore">
      {layers.map((z, i) => (
        <g key={z} className={`fig-layer fig-stack-${i}`}>
          <Plane x={0} y={0} z={z} w={130} d={92} className={i === 1 ? "fig-plate fig-plate-brand" : i === layers.length - 1 ? "fig-plate fig-plate-float" : "fig-plate"} />
          {i === layers.length - 1 && (
            <>
              <Line a={[14, 18, z]} b={[80, 18, z]} className="fig-ink" />
              <Line a={[14, 30, z]} b={[104, 30, z]} className="fig-ink" />
              <Line a={[14, 42, z]} b={[66, 42, z]} className="fig-ink" />
            </>
          )}
        </g>
      ))}
      <Note at={[130, 30, 64]} dx={34} dy={-14}>working copy</Note>
      <Note at={[130, 70, 16]} dx={30} dy={14}>checkpoint 14:02</Note>
    </Frame>
  );
}

/** FIG. 04: your repository, as a container on the crane. */
export function FigureRepository() {
  const z = 22, w = 124, d = 50, h = 48;
  const lift = z + h + 12;
  const ribs = Array.from({ length: 10 }, (_, i) => 9 + i * 11.8);
  return (
    <Frame viewBox="-153 -108 310 221" label="A shipping container labelled as your repository, lifted by a crane spreader above the dock">
      <Plane x={-12} y={-12} z={0} w={w + 24} d={d + 24} className="fig-plate fig-plate-dock" />
      <g className="fig-layer fig-lift">
        <Box x={0} y={0} z={z} w={w} d={d} h={h} tone="brand" />
        {ribs.map((rx) => (
          <Line key={rx} a={[rx, d, z + 5]} b={[rx, d, z + h - 5]} className="fig-rib" />
        ))}
        {[10, 25, 40].map((ry) => (
          <Line key={ry} a={[w, ry, z + 5]} b={[w, ry, z + h - 5]} className="fig-rib" />
        ))}
      </g>
      <g className="fig-layer fig-lift">
        {/* Cable down to a spreader frame that grips the container's four top corners. */}
        <Line a={[w / 2, d / 2, lift + 40]} b={[w / 2, d / 2, lift]} className="fig-cable" />
        <Line a={[5, 5, lift]} b={[5, 5, z + h]} className="fig-cable" />
        <Line a={[w - 5, 5, lift]} b={[w - 5, 5, z + h]} className="fig-cable" />
        <Line a={[5, d - 5, lift]} b={[5, d - 5, z + h]} className="fig-cable" />
        <Line a={[w - 5, d - 5, lift]} b={[w - 5, d - 5, z + h]} className="fig-cable" />
        <Plane x={5} y={5} z={lift} w={w - 10} d={d - 10} className="fig-spreader" />
      </g>
      <Note at={[0, 0, z + h]} dx={-24} dy={-16} align="end">your repository</Note>
    </Frame>
  );
}

/** FIG. 05: model sockets. Free models by default, or plug in your own key. */
export function FigureModels() {
  const sockets: [number, number, string, boolean][] = [
    [40, 34, "OpenCode", true],
    [104, 34, "OpenAI", false],
    [40, 92, "Anthropic", false],
    [104, 92, "Gemini", false],
  ];
  return (
    <Frame viewBox="-128 -52 310 221" label="Four model sockets: OpenCode free models are connected by default, with OpenAI, Anthropic and Gemini available for your own key">
      <Plane x={0} y={0} z={0} w={150} d={128} className="fig-plate" />
      {sockets.map(([cx, cy, , on]) => (
        <g key={`${cx}-${cy}`} className={on ? "fig-layer fig-lift" : undefined}>
          <Disc cx={cx} cy={cy} z={0} r={20} className="fig-socket" />
          {on && (
            <>
              <PuckSide cx={cx} cy={cy} z={14} r={17} h={12} className="fig-puck-side" />
              <Disc cx={cx} cy={cy} z={26} r={17} className="fig-puck-top" />
            </>
          )}
        </g>
      ))}
      <Note at={[57, 34, 26]} dx={70} dy={-34}>free models</Note>
      <Note at={[121, 92, 0]} dx={40} dy={16}>your key</Note>
    </Frame>
  );
}

export function FigureDeployment() {
  return (
    <Frame viewBox="-185 -127 433 279" width={528} label="An isometric build stack connected to a browser window" className="dash-deploy-figure">
      <Plane x={0} y={0} z={0} w={160} d={106} fill="none" stroke="var(--sy-line-3)" strokeDasharray="3 5" />
      <path d="M72 3 103-15V-26" fill="none" stroke="var(--brand-line)" strokeDasharray="3 4" />
      <circle cx={103} cy={-26} r={2} fill="var(--brand)" />
      <Box x={21} y={22} z={9} w={112} d={63} h={13} />
      <Box x={21} y={22} z={26} w={112} d={63} h={13} />
      <Box x={21} y={22} z={43} w={112} d={63} h={13} tone="brand" />
      {[34, 46, 58].map((y, index) => (
        <Line key={y} a={[33, y, 56]} b={[index === 2 ? 86 : 107, y, 56]} stroke="var(--brand-line)" strokeWidth={2} strokeLinecap="round" />
      ))}
      <Note at={[48, 85, 37]} dx={-37} dy={16} align="end">build output</Note>

      <g transform="translate(93 -103)">
        <rect width={132} height={76} rx={7} fill="var(--sy-raised)" stroke="var(--sy-line-3)" />
        <path d="M0 16H132" stroke="var(--sy-line-3)" />
        {[10, 17, 24].map((x) => <circle key={x} cx={x} cy={8} r={1.8} fill="var(--sy-ink-4)" />)}
        <rect x={12} y={29} width={46} height={5} rx={2} fill="var(--brand-line)" />
        <path d="M12 43H66m-54 7h39" stroke="var(--sy-line-3)" strokeWidth={3} strokeLinecap="round" />
        <rect x={82} y={28} width={37} height={32} rx={4} fill="var(--brand-wash)" stroke="var(--brand-line)" />
        <path d="m91 51 7-8 5 5 6-7" fill="none" stroke="var(--brand)" strokeLinecap="round" strokeLinejoin="round" />
      </g>
    </Frame>
  );
}
