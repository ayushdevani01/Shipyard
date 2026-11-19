"use client";

import { useEffect, useRef } from "react";
import { ScanLineIcon } from "lucide-react";
import type { ElementContext } from "@/lib/types";
import { isPreviewMessage, MAX_SELECTED_ELEMENTS, parseElementClick } from "@/lib/element";
import "./preview-toolbar.css";

interface ElementPickerBannerProps {
  previewUrl?: string;
  selections: ElementContext[];
  onSelect: (ctx: ElementContext) => void;
  onClear: () => void;
}

export function ElementPickerBanner({ previewUrl, selections, onSelect, onClear }: ElementPickerBannerProps) {
  const onSelectRef = useRef(onSelect);
  onSelectRef.current = onSelect;

  useEffect(() => {
    function receive(event: MessageEvent) {
      const frame = document.getElementById("shipyard-preview") as HTMLIFrameElement | null;
      if (!isPreviewMessage(event, frame?.contentWindow, previewUrl)) return;
      const context = parseElementClick(event.data);
      if (context) onSelectRef.current(context);
    }
    window.addEventListener("message", receive);
    return () => window.removeEventListener("message", receive);
  }, [previewUrl]);

  if (!selections.length) return null;
  return (
    <div className="studio-picked" role="region" aria-label="Attached element context" aria-live="polite">
      <ScanLineIcon className="studio-picked-icon" size={15} aria-hidden />
      <p className="studio-picked-text">
        <strong>{selections.length} {selections.length === 1 ? "element" : "elements"} attached</strong>
        <span> to your next message. Select up to {MAX_SELECTED_ELEMENTS}, then describe the change in chat.</span>
      </p>
      <button type="button" className="sy-btn sy-btn--ghost sy-btn--sm" aria-label="Clear selected elements" onClick={onClear}>Clear all</button>
    </div>
  );
}

