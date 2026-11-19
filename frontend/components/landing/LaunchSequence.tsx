"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { StudioFrame, useFitScale, FRAME_H } from "./StudioFrame";

const CHAPTERS = [
  {
    title: "Describe",
    body: "Say what you want in plain words. Shipyard picks a starter that already runs and opens your project with its own files, chat and preview.",
    caption: "The prompt becomes the first message, and the Portfolio starter boots in its own workspace.",
  },
  {
    title: "Build",
    body: "A coding agent works inside the project. You see every file it reads and edits, with line counts, and the preview reloads when it saves.",
    caption: "Four file operations, then a short summary of what changed.",
  },
  {
    title: "Refine",
    body: "Point at anything in the preview. The element picker sends its exact source location with your message, so “make this quieter” lands on the right line.",
    caption: "The picker attaches h1 at src/App.jsx:18 to the next message.",
  },
  {
    title: "Ship",
    body: "Publish the source to a GitHub repository you choose. The code is yours to keep developing, wherever you work. Hosting on your-project.ship-yard.page is next on the roadmap.",
    caption: "Four saved files committed to main.",
  },
] as const;

function useViewportHeight() {
  const [h, setH] = useState(800);
  useEffect(() => {
    const update = () => setH(window.innerHeight);
    update();
    window.addEventListener("resize", update);
    return () => window.removeEventListener("resize", update);
  }, []);
  return h;
}

/** Pinned on wide screens: scrolling drives the studio through four chapters. */
function PinnedSequence() {
  const section = useRef<HTMLElement>(null);
  const [state, setState] = useState({ chapter: 0, step: 0 });
  const vh = useViewportHeight();
  const { ref: stageRef, scale } = useFitScale(Math.max(320, vh - 170));

  useEffect(() => {
    let frame = 0;
    const measure = () => {
      frame = 0;
      const el = section.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      const range = el.offsetHeight - window.innerHeight;
      const p = range > 0 ? Math.min(0.9999, Math.max(0, -rect.top / range)) : 0;
      const chapter = Math.min(CHAPTERS.length - 1, Math.floor(p * CHAPTERS.length));
      const step = Math.round((p * CHAPTERS.length - chapter) * 200) / 200;
      setState((prev) => (prev.chapter === chapter && prev.step === step ? prev : { chapter, step }));
    };
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(measure);
    };
    measure();
    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    return () => {
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", onScroll);
      if (frame) cancelAnimationFrame(frame);
    };
  }, []);

  const jump = useCallback((index: number) => {
    const el = section.current;
    if (!el) return;
    const range = el.offsetHeight - window.innerHeight;
    const top = el.getBoundingClientRect().top + window.scrollY;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    window.scrollTo({ top: top + range * ((index + 0.5) / CHAPTERS.length), behavior: reduce ? "auto" : "smooth" });
  }, []);

  const { chapter, step } = state;
  return (
    <section ref={section} className="lp-seq-pinned" aria-label="The launch sequence, step by step">
      <div className="lp-seq-sticky">
        <ol className="lp-seq-steps">
          {CHAPTERS.map((item, index) => (
            <li key={item.title} data-state={index === chapter ? "current" : index < chapter ? "done" : "next"}>
              <button type="button" onClick={() => jump(index)} aria-current={index === chapter ? "step" : undefined}>
                <span className="lp-seq-num">{String(index + 1).padStart(2, "0")}</span>
                <span className="lp-seq-title">{item.title}</span>
              </button>
              <div className="lp-seq-body" aria-hidden={index !== chapter}>
                <p>{item.body}</p>
                <span className="lp-seq-progress" style={{ transform: `scaleX(${index === chapter ? step : index < chapter ? 1 : 0})` }} />
              </div>
            </li>
          ))}
        </ol>
        <figure className="lp-seq-stage">
          <div ref={stageRef} className="lp-seq-fit" style={{ height: FRAME_H * scale }}>
            <StudioFrame chapter={chapter} step={step} scale={scale} />
          </div>
          <figcaption aria-live="polite">{CHAPTERS[chapter].caption}</figcaption>
        </figure>
      </div>
    </section>
  );
}

function StaticChapter({ index }: { index: number }) {
  const { ref, scale } = useFitScale();
  const item = CHAPTERS[index];
  return (
    <li className="lp-seq-card">
      <div className="lp-seq-card-head">
        <span className="lp-seq-num">{String(index + 1).padStart(2, "0")}</span>
        <h3>{item.title}</h3>
      </div>
      <p>{item.body}</p>
      <figure>
        <div ref={ref} className="lp-seq-fit" style={{ height: FRAME_H * scale }}>
          <StudioFrame chapter={index} step={index === 3 ? 1 : 0.98} scale={scale} />
        </div>
        <figcaption>{item.caption}</figcaption>
      </figure>
    </li>
  );
}

/** Narrow screens get the same story as stacked frames, no pinning. */
function StackedSequence() {
  return (
    <ol className="lp-seq-stacked" aria-label="The launch sequence, step by step">
      {CHAPTERS.map((item, index) => <StaticChapter key={item.title} index={index} />)}
    </ol>
  );
}

export function LaunchSequence() {
  const [wide, setWide] = useState<boolean | null>(null);
  useEffect(() => {
    const query = window.matchMedia("(min-width: 1000px) and (min-height: 620px)");
    const update = () => setWide(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);
  // Render the pinned version on the server and first paint; most visitors are on wide screens.
  return wide === false ? <StackedSequence /> : <PinnedSequence />;
}
