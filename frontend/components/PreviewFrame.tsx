"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowUpRightIcon,
  CheckIcon,
  LockIcon,
  MonitorIcon,
  MousePointerClickIcon,
  RotateCwIcon,
  ScanLineIcon,
  SmartphoneIcon,
  TabletIcon,
} from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  isPreviewMessage,
  parseElementClick,
  previewOrigin,
  previewPoint,
  previewSource,
} from "@/lib/element";
import "./preview-toolbar.css";
import { openPreviewTab } from "@/lib/preview-window";

interface PreviewFrameProps {
  url?: string;
  loading?: boolean;
  error?: string;
  onReload: () => void;
  onOpen: () => Promise<string>;
  selectedCount?: number;
}

const VIEWPORTS = [
  { id: "desktop", label: "Desktop", width: undefined, Icon: MonitorIcon },
  { id: "tablet", label: "Tablet, 768 px", width: 768, Icon: TabletIcon },
  { id: "mobile", label: "Phone, 390 px", width: 390, Icon: SmartphoneIcon },
] as const;
type Viewport = (typeof VIEWPORTS)[number]["id"];

export function PreviewFrame({
  url,
  loading,
  error,
  onReload,
  onOpen,
  selectedCount = 0,
}: PreviewFrameProps) {
  const frameRef = useRef<HTMLIFrameElement>(null);
  const [parentOrigin, setParentOrigin] = useState<string>();
  const [viewport, setViewport] = useState<Viewport>("desktop");
  const [picking, setPicking] = useState(false);
  const [bridgeReady, setBridgeReady] = useState(false);
  const [pointSelection, setPointSelection] = useState(false);
  const [loadedSource, setLoadedSource] = useState<string>();
  const [frameError, setFrameError] = useState<string>();
  const [pickerNotice, setPickerNotice] = useState<string>();
  const [opening, setOpening] = useState(false);

  const iframeSrc = useMemo(
    () => (url && parentOrigin ? previewSource(url, parentOrigin) : undefined),
    [url, parentOrigin],
  );
  const frameLoading = Boolean(
    iframeSrc && loadedSource !== iframeSrc && !frameError,
  );
  const issue =
    error ||
    frameError ||
    (iframeSrc === null
      ? "The preview must use a valid, separate HTTP or HTTPS origin."
      : undefined);
  const device = VIEWPORTS.find((item) => item.id === viewport)!;

  const postMode = useCallback(
    (enabled: boolean) => {
      const origin = previewOrigin(url);
      if (!origin) return;
      frameRef.current?.contentWindow?.postMessage(
        { type: "shipyard:picker", enabled, multiple: true },
        origin,
      );
      setPicking(enabled);
      setPickerNotice(undefined);
    },
    [url],
  );

  const postPoint = (
    action: "move" | "select" | "leave",
    clientX?: number,
    clientY?: number,
  ) => {
    const frame = frameRef.current;
    const origin = previewOrigin(url);
    if (!picking || !bridgeReady || !frame || !origin) return;
    if (action === "leave") {
      frame.contentWindow?.postMessage(
        { type: "shipyard:picker_point", action },
        origin,
      );
      return;
    }
    if (clientX === undefined || clientY === undefined) return;
    const point = previewPoint(
      clientX,
      clientY,
      frame.getBoundingClientRect(),
      { width: frame.clientWidth, height: frame.clientHeight },
    );
    if (point)
      frame.contentWindow?.postMessage(
        { type: "shipyard:picker_point", action, ...point },
        origin,
      );
  };

  useEffect(() => {
    setParentOrigin(window.location.origin);
  }, []);

  useEffect(() => {
    setPicking(false);
    setBridgeReady(false);
    setPointSelection(false);
    setFrameError(undefined);
    setPickerNotice(undefined);
  }, [url]);

  useEffect(() => {
    function receive(event: MessageEvent) {
      if (!isPreviewMessage(event, frameRef.current?.contentWindow, url))
        return;
      if (!event.data || typeof event.data !== "object") return;
      if (event.data.type === "shipyard:picker_ready") {
        setBridgeReady(true);
        setPointSelection(event.data.pointSelection === true);
        setPicking(event.data.enabled === true);
      } else if (
        event.data.type === "shipyard:picker_state" &&
        typeof event.data.enabled === "boolean"
      ) {
        setPicking(event.data.enabled);
      } else if (
        event.data.type === "shipyard:element_click" &&
        parseElementClick(event.data)
      ) {
        setPickerNotice(
          "Element added. Keep selecting, or turn the picker off when done.",
        );
      } else if (
        event.data.type === "shipyard:picker_error" &&
        event.data.code === "source_unavailable"
      ) {
        setPickerNotice(
          "No source location for this element. Try a different element, or attach its file in chat.",
        );
      }
    }
    function keydown(event: KeyboardEvent) {
      if (event.key === "Escape" && picking) postMode(false);
    }
    window.addEventListener("message", receive);
    window.addEventListener("keydown", keydown);
    return () => {
      window.removeEventListener("message", receive);
      window.removeEventListener("keydown", keydown);
    };
  }, [url, postMode, picking]);

  useEffect(() => {
    if (!frameLoading) return;
    const timer = window.setTimeout(() => {
      setFrameError(
        "The preview is taking longer than expected. Reload to reconnect to the dev server.",
      );
    }, 60_000);
    return () => window.clearTimeout(timer);
  }, [frameLoading, iframeSrc]);

  const reload = () => {
    postMode(false);
    setBridgeReady(false);
    setFrameError(undefined);
    setLoadedSource(undefined);
    onReload();
  };

  const stopped = issue === "Preview stopped.";
  const starting = Boolean(loading || frameLoading);
  const status = stopped ? "Stopped" : issue
    ? "Needs attention"
    : starting
      ? "Starting"
      : bridgeReady
        ? "Live"
        : iframeSrc && loadedSource === iframeSrc
          ? "Loaded"
          : "Not running";
  const tone = stopped
    ? "idle"
    : issue
      ? "danger"
      : starting
        ? "warn"
        : status === "Live" || status === "Loaded"
          ? "ok"
          : "idle";
  let address = "No preview";
  try {
    if (url) {
      const parsed = new URL(url);
      address = `${parsed.host}${parsed.pathname === "/" ? "" : parsed.pathname}`;
    }
  } catch {
    address = url ?? address;
  }

  return (
    <section className="shipyard-preview" aria-label="Live app preview">
      <div className="shipyard-preview-header">
        <div className="studio-address" title={url || "The preview is not running"}>
          <LockIcon aria-hidden className="studio-address-lock" />
          <span className="studio-address-text">{address}</span>
          <span className="studio-address-status" data-tone={tone}>
            <span className="sy-dot" data-tone={tone} data-pulse={starting ? "true" : undefined} aria-hidden />
            {status}
          </span>
        </div>
        <div
          className="studio-devices"
          role="group"
          aria-label="Preview viewport size"
        >
          {VIEWPORTS.map(({ id, label, Icon }) => (
            <Tooltip key={id}>
              <TooltipTrigger
                render={
                  <button
                    type="button"
                    aria-label={label}
                    aria-pressed={viewport === id}
                    className="studio-icon-toggle"
                    onClick={() => setViewport(id)}
                  >
                    <Icon aria-hidden />
                  </button>
                }
              />
              <TooltipContent>{label}</TooltipContent>
            </Tooltip>
          ))}
        </div>
        <Tooltip>
          <TooltipTrigger
            render={
              <button
                type="button"
                className="studio-picker-toggle"
                aria-label="Select elements"
                aria-pressed={picking}
                disabled={!bridgeReady || Boolean(issue) || starting}
                onClick={() => postMode(!picking)}
              >
                <ScanLineIcon aria-hidden />
                <span>{picking ? "Picking" : "Select"}</span>
                {selectedCount > 0 && <span className="studio-picker-count">{selectedCount}</span>}
              </button>
            }
          />
          <TooltipContent>
            {picking
              ? "Click elements to attach them. Press Esc to stop picking."
              : bridgeReady
                ? `Point at elements to change${selectedCount ? `, ${selectedCount} attached` : ""}`
                : "The picker turns on once the preview finishes loading"}
          </TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger
            render={
              <button
                type="button"
                className="studio-icon-button"
                aria-label="Reload preview"
                disabled={loading}
                onClick={reload}
              >
                <RotateCwIcon
                  aria-hidden
                  className={starting ? "shipyard-preview-spin" : undefined}
                />
              </button>
            }
          />
          <TooltipContent>Reload preview</TooltipContent>
        </Tooltip>
        {url && !issue ? (
          <Tooltip>
            <TooltipTrigger
              render={
                <button
                  type="button"
                  className="studio-icon-button"
                  disabled={opening}
                  onClick={async () => {
                    const origin = previewOrigin(url);
                    if (!origin || opening) return;
                    setOpening(true);
                    try { await openPreviewTab(onOpen, origin); }
                    catch (err) { setPickerNotice(err instanceof Error ? err.message : "Could not open preview."); }
                    finally { setOpening(false); }
                  }}
                  aria-label="Open preview in a new tab"
                >
                  <ArrowUpRightIcon aria-hidden />
                </button>
              }
            />
            <TooltipContent>Open in a new tab</TooltipContent>
          </Tooltip>
        ) : null}
      </div>

      <div className={`shipyard-preview-canvas${picking ? " is-picking" : ""}`}>
        <div className="shipyard-preview-scroll">
          {iframeSrc ? (
            <div
              className={`shipyard-preview-device is-${viewport}`}
              style={{ width: device.width ?? "100%" }}
            >
              <iframe
                ref={frameRef}
                id="shipyard-preview"
                key={iframeSrc}
                src={iframeSrc}
                title="App preview"
                className="shipyard-preview-iframe"
                sandbox="allow-scripts allow-same-origin allow-forms"
                referrerPolicy="no-referrer"
                onLoad={() => {
                  setLoadedSource(iframeSrc);
                  setFrameError(undefined);
                  setPicking(false);
                  setBridgeReady(false);
                  const origin = previewOrigin(url);
                  if (origin)
                    frameRef.current?.contentWindow?.postMessage(
                      { type: "shipyard:picker_ping" },
                      origin,
                    );
                }}
                onError={() =>
                  setFrameError(
                    "The preview could not be loaded. Check the workspace and try again.",
                  )
                }
              />
              {picking && bridgeReady && pointSelection && (
                <button
                  type="button"
                  className="shipyard-preview-picker-surface"
                  aria-label="Pick an element in the preview"
                  title="Click an element to attach its source. Enter selects the center element; Escape cancels."
                  onPointerMove={(event) =>
                    postPoint("move", event.clientX, event.clientY)
                  }
                  onPointerLeave={() => postPoint("leave")}
                  onClick={(event) => {
                    const rect = frameRef.current?.getBoundingClientRect();
                    if (event.detail === 0 && rect) {
                      postPoint(
                        "select",
                        rect.left + rect.width / 2,
                        rect.top + rect.height / 2,
                      );
                    } else {
                      postPoint("select", event.clientX, event.clientY);
                    }
                  }}
                />
              )}
            </div>
          ) : null}
        </div>

        {(!iframeSrc || frameLoading || issue) && (
          <div
            className="shipyard-preview-placeholder"
            data-state={stopped ? "stopped" : issue ? "error" : starting ? "starting" : "idle"}
            role={issue && !stopped ? "alert" : "status"}
          >
            <svg className="studio-preview-figure" viewBox="0 0 160 104" aria-hidden="true" fill="none">
              <rect x="0.5" y="0.5" width="159" height="103" rx="7" className="fig-frame" />
              <path d="M0.5 16.5h159" className="fig-rule" />
              <circle cx="9" cy="8.5" r="2" className="fig-dot" />
              <circle cx="16" cy="8.5" r="2" className="fig-dot" />
              <circle cx="23" cy="8.5" r="2" className="fig-dot" />
              <rect x="12" y="28" width="62" height="7" rx="2" className="fig-block" />
              <rect x="12" y="40" width="96" height="4" rx="2" className="fig-line" />
              <rect x="12" y="49" width="80" height="4" rx="2" className="fig-line" />
              <rect x="12" y="64" width="40" height="12" rx="3" className="fig-accent" />
              <path d="M118 28h30v48h-30z" className="fig-dash" />
              <path d="M0.5 92.5h159" className="fig-rule" />
            </svg>
            <strong>
              {stopped ? "The preview is stopped" : issue ? "The preview didn’t load"
                : starting ? "Starting the dev server…" : "No preview running"}
            </strong>
            <p>
              {stopped ? "Run the dev server again to see your app here." : issue ||
                (starting
                  ? "Installing dependencies and waiting for the first page. Larger starters can take a minute."
                  : "Start the dev server to watch changes land as the agent works.")}
            </p>
            {!starting ? (
              <button
                type="button"
                className="sy-btn sy-btn--secondary sy-btn--sm"
                onClick={reload}
              >
                <RotateCwIcon aria-hidden />
                {issue && !stopped ? "Try again" : "Start the preview"}
              </button>
            ) : null}
          </div>
        )}
      </div>

      <div className="shipyard-preview-footer" aria-live="polite" data-picking={picking || undefined}>
        {picking ? (
          <MousePointerClickIcon aria-hidden />
        ) : pickerNotice?.startsWith("Element added") ? (
          <CheckIcon aria-hidden />
        ) : null}
        <span className="shipyard-preview-footer-text">
          {picking
            ? pickerNotice ||
              "Click elements to attach them to your next message. Press Esc to use the app normally."
            : pickerNotice ||
              (iframeSrc && !issue ? "Reloads automatically when files change" : "Preview disconnected")}
        </span>
        <span className="shipyard-preview-width">
          {device.width ? `${device.width}px` : "Fluid width"}
        </span>
      </div>
    </section>
  );
}
