"use client";

import { useEffect, useRef, useState, type CSSProperties } from "react";
import {
  ArrowUp, Check, Code2, Eye, FileCode2, FilePlus2, GitBranch, Laptop, Loader2, MousePointer2, RotateCw, Smartphone, Tablet,
} from "lucide-react";
import { BrandMark } from "@/components/BrandMark";

export const FRAME_W = 980;
export const FRAME_H = 612;

const PROMPT = "Build an editorial portfolio for Studio Vale. Give each project a short case study that opens in place.";
const REFINE = "Make the heading quieter: smaller, and lighter.";

const clamp = (v: number, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v));
/** Map a step range [a, b] onto 0..1. */
const span = (step: number, a: number, b: number) => clamp((step - a) / (b - a));
const typed = (text: string, t: number) => text.slice(0, Math.round(text.length * clamp(t)));

/** Scale a fixed-size stage to the width (and optionally height) of its container. */
export function useFitScale(maxHeight?: number) {
  const ref = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(1);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const update = () => {
      const byWidth = el.clientWidth / FRAME_W;
      const byHeight = maxHeight ? maxHeight / FRAME_H : Infinity;
      setScale(Math.min(byWidth, byHeight, 1.15));
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, [maxHeight]);
  return { ref, scale };
}

type ToolLine = { icon: "read" | "edit" | "new"; path: string; add?: number; del?: number };
const BUILD_LINES: ToolLine[] = [
  { icon: "read", path: "src/App.jsx" },
  { icon: "edit", path: "src/App.jsx", add: 24, del: 6 },
  { icon: "new", path: "src/components/CaseStudy.jsx", add: 31 },
  { icon: "edit", path: "src/styles.css", add: 48, del: 12 },
];

function Tool({ line, shown }: { line: ToolLine; shown: boolean }) {
  const Icon = line.icon === "read" ? Eye : line.icon === "new" ? FilePlus2 : FileCode2;
  const verb = line.icon === "read" ? "Read" : line.icon === "new" ? "Created" : "Edited";
  return (
    <div className="sf-tool" data-shown={shown}>
      <Icon aria-hidden />
      <span className="sf-tool-verb">{verb}</span>
      <code>{line.path}</code>
      {line.add ? <span className="sf-add">+{line.add}</span> : null}
      {line.del ? <span className="sf-del">−{line.del}</span> : null}
    </div>
  );
}

function Preview({ variant, picking, outline }: { variant: "starter" | "built" | "refined"; picking: boolean; outline: number }) {
  const rows = [
    { title: "Reading room", meta: "Cultural / Editorial", year: "2026", body: "An identity and publishing system for a neighbourhood library, built around a weekly reading list." },
    { title: "Field notes", meta: "Digital / Product", year: "2025" },
    { title: "Low tide", meta: "Wayfinding", year: "2025" },
  ];
  return (
    <div className="sf-site" data-variant={variant}>
      <div className="sf-site-nav"><b>Studio Vale</b><span>About the studio</span></div>
      <div className="sf-site-kicker">Sample portfolio</div>
      <div className="sf-site-h1-wrap">
        <h4 className="sf-site-h1">Design for places<br />people share.</h4>
        {picking && (
          <div className="sf-pick" style={{ opacity: outline }} aria-hidden>
            <span className="sf-pick-label">h1 · src/App.jsx:18</span>
          </div>
        )}
      </div>
      <p className="sf-site-lede">Selected identities, interfaces, and publishing projects.</p>
      <div className="sf-site-list">
        {rows.map((row, i) => (
          <div className="sf-site-row" key={row.title} data-open={variant !== "starter" && i === 0}>
            <div className="sf-site-row-head">
              <span>{row.title}</span>
              <small>{variant === "starter" ? row.meta : row.year}</small>
            </div>
            {variant !== "starter" && i === 0 && <p>{row.body}</p>}
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * A faithful, simplified replica of the Shipyard studio. `chapter` 0–3 maps to
 * Describe, Build, Refine and Ship; `step` 0–1 is progress inside that chapter.
 */
export function StudioFrame({ chapter, step, scale = 1 }: { chapter: number; step: number; scale?: number }) {
  // Describe
  const typing = chapter === 0 ? span(step, 0.02, 0.4) : 1;
  const sent = chapter > 0 || step > 0.45;
  const boot = chapter === 0 ? span(step, 0.5, 0.95) : 1;
  const bootDone = chapter > 0 || step > 0.96;
  // Build
  const buildLines = chapter === 1 ? Math.floor(span(step, 0.05, 0.6) * (BUILD_LINES.length + 0.99)) : chapter > 1 ? BUILD_LINES.length : 0;
  const reloaded = chapter > 1 || (chapter === 1 && step > 0.62);
  const summary = chapter > 1 || (chapter === 1 && step > 0.72);
  // Refine
  const picking = chapter === 2 && step < 0.72;
  const outline = chapter === 2 ? span(step, 0.04, 0.22) : 0;
  const chip = chapter === 2 && step > 0.3 && step < 0.75;
  const refineTyped = chapter === 2 ? typed(REFINE, span(step, 0.32, 0.62)) : "";
  const refineSent = chapter > 2 || (chapter === 2 && step > 0.72);
  const refined = chapter > 2 || (chapter === 2 && step > 0.84);
  // Ship
  const dialog = chapter === 3;
  const publishing = chapter === 3 && step > 0.42 && step < 0.66;
  const published = chapter === 3 && step >= 0.66;

  const composer = chapter === 0 && !sent ? typed(PROMPT, typing) : chapter === 2 && !refineSent ? refineTyped : "";
  const variant = refined ? "refined" : reloaded ? "built" : "starter";
  const running = (chapter === 0 && sent) || (chapter === 1 && !summary) || (chapter === 2 && refineSent && !refined);

  return (
    <div className="sf" style={{ "--sf-scale": scale } as CSSProperties} aria-hidden>
      <div className="sf-bar">
        <span className="sf-bar-crumbs"><BrandMark size={15} tone="brand" /><span>Projects</span><i>/</i><b>Studio Vale</b></span>
        <span className="sf-bar-actions">
          <span className="sf-btn sf-btn-ghost">Activity</span>
          <span className="sf-btn sf-btn-light" data-active={dialog}>Publish</span>
          <span className="sf-avatar">MG</span>
        </span>
      </div>
      <div className="sf-body">
        <div className="sf-chat">
          <div className="sf-chat-head"><span>Chat</span><small>studio-vale</small></div>
          <div className="sf-thread">
            {!sent && (
              <div className="sf-empty">
                <b>What should we build first?</b>
                <span>Describe a change, or start from one of these.</span>
              </div>
            )}
            {sent && <div className="sf-bubble">{PROMPT}</div>}
            {sent && chapter === 0 && (
              <div className="sf-status"><i className="sf-pulse" />Setting up studio-vale from the Portfolio starter</div>
            )}
            {chapter >= 1 && (
              <div className="sf-turn">
                {BUILD_LINES.map((line, i) => <Tool key={i} line={line} shown={i < buildLines} />)}
                {summary && (
                  <p className="sf-say">
                    Each project is now a row that opens in place with a short case study. Only one stays open at a time.
                  </p>
                )}
              </div>
            )}
            {chapter >= 2 && refineSent && (
              <>
                <div className="sf-bubble">
                  <span className="sf-chip-inline">h1 · src/App.jsx:18</span>
                  {REFINE}
                </div>
                {refined && (
                  <div className="sf-turn">
                    <Tool line={{ icon: "edit", path: "src/styles.css", add: 3, del: 2 }} shown />
                  </div>
                )}
              </>
            )}
            {running && chapter > 0 && <div className="sf-status"><i className="sf-pulse" />Working</div>}
          </div>
          <div className="sf-composer" data-focus={composer.length > 0}>
            {chip && <span className="sf-chip">1. h1 · src/App.jsx:18</span>}
            <div className="sf-composer-text">
              {composer || <span className="sf-placeholder">Describe a change or ask a question…</span>}
              {composer && <i className="sf-caret" />}
            </div>
            <div className="sf-composer-foot">
              <span className="sf-model">OpenCode · free model</span>
              <span className="sf-send" data-ready={composer.length > 0}><ArrowUp /></span>
            </div>
          </div>
        </div>
        <div className="sf-work">
          <div className="sf-work-head">
            <span className="sf-seg"><span data-on>
              <Eye />Preview</span><span><Code2 />Code</span></span>
            <span className="sf-branch"><GitBranch />main</span>
          </div>
          <div className="sf-panel">
            <div className="sf-toolbar">
              <span className="sf-url"><i className="sf-dot" data-on={bootDone} />localhost:5173<span>/</span></span>
              <span className="sf-tools">
                <Laptop data-on="true" /><Tablet /><Smartphone />
                <span className="sf-sep" />
                <MousePointer2 data-on={picking} />
                <RotateCw className={reloaded && chapter === 1 && step < 0.7 ? "sf-spin" : undefined} />
              </span>
            </div>
            <div className="sf-viewport">
              {!bootDone ? (
                <div className="sf-boot">
                  <b>Starting your workspace</b>
                  {[
                    ["Copying the Portfolio starter", 0.15],
                    ["Installing dependencies", 0.55],
                    ["Starting the preview server", 0.9],
                  ].map(([label, at]) => {
                    const done = boot >= (at as number);
                    const active = !done && boot >= (at as number) - 0.35;
                    return (
                      <span key={label as string} className="sf-boot-step" data-state={done ? "done" : active ? "active" : "wait"}>
                        {done ? <Check /> : active ? <Loader2 className="sf-spin" /> : <i />}
                        {label}
                      </span>
                    );
                  })}
                </div>
              ) : (
                <Preview variant={variant} picking={picking} outline={outline} />
              )}
              {picking && outline > 0.5 && <MousePointer2 className="sf-cursor" />}
            </div>
          </div>
        </div>
      </div>

      {dialog && (
        <div className="sf-dialog-scrim" data-in={step > 0.04}>
          <div className="sf-dialog">
            {!published ? (
              <>
                <b className="sf-dialog-title">Publish to GitHub</b>
                <span className="sf-dialog-sub">Commit the saved project files to a repository you choose.</span>
                <span className="sf-field"><small>Repository</small><code>mihir/studio-vale</code></span>
                <span className="sf-field"><small>Branch</small><code>main</code></span>
                <div className="sf-files">
                  {["src/App.jsx", "src/components/CaseStudy.jsx", "src/styles.css", "index.html"].map((file) => (
                    <span key={file}><Check />{file}</span>
                  ))}
                </div>
                <span className="sf-dialog-foot">
                  <span className="sf-btn sf-btn-ghost">Cancel</span>
                  <span className="sf-btn sf-btn-light" data-busy={publishing}>{publishing ? <><Loader2 className="sf-spin" />Publishing…</> : "Publish 4 files"}</span>
                </span>
              </>
            ) : (
              <div className="sf-done">
                <span className="sf-done-mark"><Check /></span>
                <b className="sf-dialog-title">Published to mihir/studio-vale</b>
                <span className="sf-dialog-sub">Commit <code>8f3c2a1</code> on main. The code is in your repository now.</span>
                <span className="sf-dialog-foot"><span className="sf-btn sf-btn-ghost">Close</span><span className="sf-btn sf-btn-light">Open on GitHub</span></span>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
