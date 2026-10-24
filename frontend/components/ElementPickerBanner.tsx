"use client";

import { useEffect, useRef } from "react";
import { ScanLineIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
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
    <div className="shipyard-element-context" role="region" aria-label="Attached element context" aria-live="polite">
      <ScanLineIcon className="shipyard-element-context-icon" size={16} aria-hidden />
      <div className="shipyard-element-context-body">
        <strong>{selections.length} {selections.length === 1 ? "element" : "elements"} attached to your next message</strong>
        <p>Keep selecting up to {MAX_SELECTED_ELEMENTS}, then describe the edit in chat. Remove individual elements from their chips.</p>
      </div>
      <Button type="button" variant="ghost" size="sm" aria-label="Clear selected elements" onClick={onClear}>Clear all</Button>
    </div>
  );
}

