"use client";

import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { ArrowUp, Layers2 } from "lucide-react";
import { StarterGlyph } from "@/components/StarterArtwork";
import { MAX_PROMPT_LENGTH } from "@/lib/prompt-handoff";

export interface PromptExample {
  label: string;
  prompt: string;
  starter: string;
}

/** Real, specific examples. Each maps to the starter it is most likely to use. */
export const PROMPT_EXAMPLES: PromptExample[] = [
  {
    label: "Ceramics studio portfolio",
    starter: "react-portfolio",
    prompt: "Build a portfolio for Kiln & Clay, a small ceramics studio. Show recent pieces in a grid, a short about section and a contact form for commissions.",
  },
  {
    label: "Dispatch dashboard",
    starter: "react-dashboard",
    prompt: "Build an operations dashboard for a five-person delivery team. Group today's orders by status and let me filter them by driver.",
  },
  {
    label: "Launch page with waitlist",
    starter: "react-landing",
    prompt: "Build a launch page for Streak, a habit tracker. Include a short product demo, two pricing plans and a waitlist form.",
  },
  {
    label: "Notes app on Postgres",
    starter: "nextjs-postgres",
    prompt: "Build a notes app backed by Postgres. Notes have a title, a body and tags, and the list can be searched.",
  },
];

interface PromptComposerProps {
  value: string;
  onChange: (value: string) => void;
  onSubmit: () => void;
  /** Name of the starter Shipyard would pick for the current text. */
  suggestedStarter?: { id: string; name: string };
  examples?: PromptExample[];
  disabled?: boolean;
}

export interface PromptComposerHandle {
  focus: () => void;
}

export const PromptComposer = forwardRef<PromptComposerHandle, PromptComposerProps>(function PromptComposer(
  { value, onChange, onSubmit, suggestedStarter, examples = PROMPT_EXAMPLES, disabled },
  ref,
) {
  const textarea = useRef<HTMLTextAreaElement>(null);
  useImperativeHandle(ref, () => ({ focus: () => textarea.current?.focus() }), []);

  useEffect(() => {
    const element = textarea.current;
    if (!element) return;
    element.style.height = "auto";
    element.style.height = `${Math.min(element.scrollHeight, 260)}px`;
  }, [value]);

  const ready = value.trim().length > 0 && !disabled;

  return (
    <div className="dash-composer-wrap">
      <form
        className="dash-composer"
        onSubmit={(event) => {
          event.preventDefault();
          if (ready) onSubmit();
        }}
      >
        <label htmlFor="dash-prompt" className="sr-only">Describe the app you want to build</label>
        <textarea
          id="dash-prompt"
          ref={textarea}
          rows={3}
          value={value}
          maxLength={MAX_PROMPT_LENGTH}
          disabled={disabled}
          placeholder="Describe an app. For example: a booking page for a bike repair shop with a weekly calendar."
          onChange={(event) => onChange(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
              event.preventDefault();
              if (ready) onSubmit();
            }
          }}
        />
        <div className="dash-composer-bar">
          <span className="dash-composer-starter" aria-live="polite">
            {suggestedStarter && value.trim() ? (
              <>
                <StarterGlyph id={suggestedStarter.id} size={13} />
                Starts from {suggestedStarter.name}
              </>
            ) : (
              <>
                <Layers2 size={13} strokeWidth={1.75} aria-hidden />
                Shipyard picks a starter from your description
              </>
            )}
          </span>
          <span className="dash-composer-hint" aria-hidden="true">
            <kbd className="sy-kbd">↵</kbd> to continue
          </span>
          <button type="submit" className="dash-composer-send" disabled={!ready} aria-label="Continue to create the project">
            <ArrowUp size={16} strokeWidth={2} />
          </button>
        </div>
      </form>
      {examples.length > 0 && (
        <div className="dash-examples" role="group" aria-label="Example prompts">
          {examples.map((example) => (
            <button
              key={example.label}
              type="button"
              className="dash-example"
              disabled={disabled}
              onClick={() => {
                onChange(example.prompt);
                textarea.current?.focus();
              }}
            >
              <StarterGlyph id={example.starter} size={13} />
              {example.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
});
