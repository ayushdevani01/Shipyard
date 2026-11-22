"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowRight, ExternalLink, Loader2, Monitor, RotateCw, Smartphone, X } from "lucide-react";
import { StarterStack } from "./StarterStack";
import "./dialog.css";
import "./starter-preview-dialog.css";

interface StarterPreviewDialogProps {
  name: string;
  stack?: string[];
  url: string;
  onClose: () => void;
  onUse: () => void;
}

export function StarterPreviewDialog({ name, stack, url, onClose, onUse }: StarterPreviewDialogProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const handoffAnimation = useRef<Animation | null>(null);
  const [mobile, setMobile] = useState(false);
  const [loading, setLoading] = useState(true);
  const [revision, setRevision] = useState(0);
  const [handingOff, setHandingOff] = useState(false);

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => {
      handoffAnimation.current?.cancel();
      element?.close();
    };
  }, []);

  function useStarter() {
    const element = dialog.current;
    if (handoffAnimation.current) return;
    if (!element || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      onUse();
      return;
    }

    const { transform, opacity } = getComputedStyle(element);
    const animation = element.animate([
      { transform, opacity },
      { transform: "translateY(4px) scale(0.9)", opacity: 0 },
    ], { duration: 170, easing: "cubic-bezier(0.4, 0, 0.75, 1)", fill: "forwards" });
    handoffAnimation.current = animation;
    setHandingOff(true);
    void animation.finished.then(onUse, () => { /* Dismissing the preview cancels the handoff. */ });
  }

  return (
    <dialog
      className="dlg starter-preview-dialog"
      ref={dialog}
      aria-labelledby="starter-preview-title"
      onCancel={(event) => { event.preventDefault(); onClose(); }}
    >
      <div className="starter-preview-layout">
        <header className="starter-preview-header">
          <div className="starter-preview-heading">
            <span className="starter-preview-label">Live preview</span>
            <h2 id="starter-preview-title" title={name}>{name}</h2>
          </div>
          <div className="starter-preview-devices" role="group" aria-label="Preview viewport">
            <button type="button" aria-label="Desktop" title="Desktop" aria-pressed={!mobile} onClick={() => setMobile(false)}>
              <Monitor size={15} aria-hidden /> <span>Desktop</span>
            </button>
            <button type="button" aria-label="Mobile" title="Mobile" aria-pressed={mobile} onClick={() => setMobile(true)}>
              <Smartphone size={15} aria-hidden /> <span>Mobile</span>
            </button>
          </div>
          <div className="starter-preview-utilities">
            <button type="button" className="dlg-close" aria-label="Reload preview" title="Reload preview" onClick={() => { setLoading(true); setRevision((value) => value + 1); }}>
              <RotateCw size={15} aria-hidden />
            </button>
            <a className="dlg-close" href={url} target="_blank" rel="noopener noreferrer" aria-label="Open preview in a new tab" title="Open preview in a new tab">
              <ExternalLink size={15} aria-hidden />
            </a>
            <button className="dlg-close" type="button" aria-label="Close live preview" title="Close live preview" onClick={onClose} autoFocus>
              <X size={17} strokeWidth={1.75} aria-hidden />
            </button>
          </div>
        </header>
        <div className="starter-preview-stage" aria-busy={loading}>
          <div className="starter-preview-viewport" data-mobile={mobile}>
            <iframe key={revision} src={url} title={`${name} live preview`} sandbox="allow-scripts allow-forms" referrerPolicy="no-referrer" onLoad={() => setLoading(false)} />
            {loading && <div className="starter-preview-loading" role="status"><Loader2 size={16} className="animate-spin" aria-hidden /> Loading preview…</div>}
          </div>
        </div>
        <footer className="starter-preview-footer">
          <StarterStack stack={stack} />
          <button type="button" className="sy-btn sy-btn--brand sy-btn--sm" onClick={useStarter} disabled={handingOff}>
            Use starter <ArrowRight size={15} aria-hidden />
          </button>
        </footer>
      </div>
    </dialog>
  );
}
