"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowUp, Database, LayoutDashboard, LayoutTemplate, Palette } from "lucide-react";
import { MAX_PROMPT_LENGTH, saveDraftPrompt, suggestStarter } from "@/lib/prompt-handoff";

const STARTERS: Record<string, string> = {
  "react-portfolio": "Portfolio",
  "react-dashboard": "Dashboard",
  "react-landing": "SaaS landing page",
  "nextjs-postgres": "Next.js + Postgres",
  "react-vite": "Blank React",
};
const STACK: Record<string, string> = {
  "nextjs-postgres": "Next.js, Postgres",
};
const STARTER_IDS = Object.keys(STARTERS);

const EXAMPLES = [
  {
    label: "Studio portfolio",
    Icon: Palette,
    prompt: "Build an editorial portfolio for Studio Vale, with a short case study that opens in place for each project.",
  },
  {
    label: "Orders dashboard",
    Icon: LayoutDashboard,
    prompt: "Make a dashboard for a small shop's outbound orders, with a status filter and a running total.",
  },
  {
    label: "Launch page",
    Icon: LayoutTemplate,
    prompt: "Create a launch page for a bike-repair booking app, with a waitlist form and a pricing section.",
  },
  {
    label: "Notes app with a database",
    Icon: Database,
    prompt: "Build a notes app with accounts and search, storing everything in Postgres.",
  },
];

/** Cycles example prompts through the placeholder, typing them out like someone would. */
function useTypedPlaceholder(active: boolean) {
  const [text, setText] = useState(EXAMPLES[0].prompt);
  useEffect(() => {
    if (!active || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    let example = 0;
    let index = 0;
    let deleting = false;
    let timer: ReturnType<typeof setTimeout>;
    const tick = () => {
      const target = EXAMPLES[example].prompt;
      if (!deleting) {
        index = Math.min(target.length, index + 1 + Math.floor(Math.random() * 2));
        setText(target.slice(0, index));
        if (index >= target.length) {
          deleting = true;
          timer = setTimeout(tick, 2600);
          return;
        }
        timer = setTimeout(tick, 28 + Math.random() * 40);
      } else {
        index = Math.max(0, index - 4);
        setText(target.slice(0, index));
        if (index === 0) {
          deleting = false;
          example = (example + 1) % EXAMPLES.length;
          timer = setTimeout(tick, 400);
          return;
        }
        timer = setTimeout(tick, 14);
      }
    };
    setText("");
    timer = setTimeout(tick, 900);
    return () => clearTimeout(timer);
  }, [active]);
  return text;
}

export function HeroPrompt({ signedIn }: { signedIn: boolean }) {
  const router = useRouter();
  const [prompt, setPrompt] = useState("");
  const [focused, setFocused] = useState(false);
  const [going, setGoing] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const placeholder = useTypedPlaceholder(!focused && !prompt);
  const starter = suggestStarter(prompt || EXAMPLES[0].prompt, STARTER_IDS) ?? "react-vite";
  const ready = prompt.trim().length > 0;

  // Grow with the text, up to a comfortable limit.
  useEffect(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 220)}px`;
  }, [prompt]);

  function go() {
    if (!ready || going) return;
    setGoing(true);
    saveDraftPrompt(prompt);
    router.push(signedIn ? "/dashboard" : "/login");
  }

  function applyExample(text: string) {
    setPrompt(text);
    requestAnimationFrame(() => {
      const el = field.current;
      if (!el) return;
      el.focus();
      el.setSelectionRange(text.length, text.length);
    });
  }

  return (
    <div className="lp-prompt-wrap">
      <form
        className="lp-prompt"
        data-focused={focused}
        onSubmit={(event) => {
          event.preventDefault();
          go();
        }}
      >
        <label htmlFor="lp-prompt-field" className="sr-only">Describe the app you want to build</label>
        <textarea
          id="lp-prompt-field"
          ref={field}
          rows={3}
          maxLength={MAX_PROMPT_LENGTH}
          value={prompt}
          placeholder={placeholder}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          onChange={(event) => setPrompt(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
              event.preventDefault();
              go();
            }
          }}
        />
        <div className="lp-prompt-foot">
          <span className="lp-prompt-starter" aria-live="polite">
            <span className="lp-prompt-starter-label">Starts from</span>
            <b>{STARTERS[starter]}</b>
            <span className="lp-prompt-stack">{STACK[starter] ?? "React, Vite"}</span>
          </span>
          <span className="lp-prompt-hint" aria-hidden="true"><kbd className="sy-kbd">↵</kbd> to start</span>
          <button type="submit" className="lp-prompt-send" disabled={!ready || going} aria-label={signedIn ? "Create this project" : "Sign in and create this project"}>
            <ArrowUp aria-hidden />
          </button>
        </div>
      </form>
      <div className="lp-examples" role="group" aria-label="Example prompts">
        {EXAMPLES.map(({ label, prompt: text, Icon }) => (
          <button key={label} type="button" onClick={() => applyExample(text)}>
            <Icon aria-hidden />
            {label}
          </button>
        ))}
      </div>
    </div>
  );
}
