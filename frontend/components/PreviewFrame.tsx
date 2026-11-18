"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  CheckIcon,
  GlobeIcon,
  MonitorIcon,
  MousePointerClickIcon,
  RotateCwIcon,
  ScanLineIcon,
  SmartphoneIcon,
  TabletIcon,
} from "lucide-react";
import { Button } from "@/components/ui/button";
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

interface PreviewFrameProps {
  url?: string;
  loading?: boolean;
  error?: string;
  onReload: () => void;
  selectedCount?: number;
}

const VIEWPORTS = [
  { id: "desktop", label: "Desktop", width: undefined, Icon: MonitorIcon },
  { id: "tablet", label: "Tablet · 768 px", width: 768, Icon: TabletIcon },
  { id: "mobile", label: "Mobile · 390 px", width: 390, Icon: SmartphoneIcon },
] as const;
type Viewport = (typeof VIEWPORTS)[number]["id"];

export function PreviewFrame({
  url,
  loading,
  error,
  onReload,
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
  const status = stopped ? "Stopped" : issue
    ? "Needs attention"
    : loading || frameLoading
      ? "Starting"
      : bridgeReady
        ? "Live"
        : iframeSrc && loadedSource === iframeSrc
          ? "Loaded"
          : "Standby";

  return (
    <section className="shipyard-preview" aria-label="Live app preview">
      <div className="shipyard-preview-header">
        <div className="shipyard-preview-title">
          <GlobeIcon size={14} aria-hidden />
          <span>App preview</span>
          <span
            className={`shipyard-preview-status${status === "Live" || status === "Loaded" ? " is-live" : ""}`}
          >
            <span aria-hidden />
            {status}
          </span>
        </div>
        <div
          className="shipyard-preview-devices"
          role="group"
          aria-label="Preview viewport size"
        >
          {VIEWPORTS.map(({ id, label, Icon }) => (
            <Tooltip key={id}>
              <TooltipTrigger
                render={
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={label}
                    aria-pressed={viewport === id}
                    className={`shipyard-preview-icon${viewport === id ? " is-active" : ""}`}
                    onClick={() => setViewport(id)}
                  >
                    <Icon size={15} />
                  </Button>
                }
              />
              <TooltipContent>{label}</TooltipContent>
            </Tooltip>
          ))}
          <span className="shipyard-preview-tool-divider" aria-hidden />
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className={`shipyard-preview-icon${picking ? " is-active" : ""}`}
                  aria-label="Select elements"
                  aria-pressed={picking}
                  disabled={
                    !bridgeReady || Boolean(issue) || loading || frameLoading
                  }
                  onClick={() => postMode(!picking)}
                >
                  <ScanLineIcon size={15} />
                </Button>
              }
            />
            <TooltipContent>
              {picking
                ? "Turn picker off to interact with your app"
                : bridgeReady
                  ? `Select elements to edit${selectedCount ? ` · ${selectedCount} attached` : ""}`
                  : "Waiting for the preview selection bridge"}
            </TooltipContent>
          </Tooltip>
        </div>
        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="shipyard-preview-icon"
                aria-label="Reload preview"
                disabled={loading}
                onClick={reload}
              >
                <RotateCwIcon
                  size={14}
                  className={
                    loading || frameLoading
                      ? "shipyard-preview-spin"
                      : undefined
                  }
                />
              </Button>
            }
          />
          <TooltipContent>Reload preview</TooltipContent>
        </Tooltip>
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
            role={issue && !stopped ? "alert" : "status"}
          >
            <div className={`preview-drawing drawing-${viewport}${loading || frameLoading ? " drawing-loading" : ""}`} aria-hidden="true">
              <div className="preview-wireframe">
                <div className="preview-wireframe-bar"><i /><i /><i /></div>
                <div className="preview-wireframe-layout"><i /><i /><i /></div>
              </div>
            </div>
            <strong>
              {stopped ? "Preview stopped" : issue ? "Couldn’t open the preview"
                : loading || frameLoading ? "Starting the preview…" : "No preview running"}
            </strong>
            <p>
              {stopped ? "Start the dev server to see your app again." : issue ||
                (loading || frameLoading
                  ? "Connecting to your project’s dev server."
                  : "Start the dev server to see changes as you build.")}
            </p>
            {!loading && !frameLoading ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={reload}
              >
                <RotateCwIcon size={14} />
                {issue && !stopped ? "Retry preview" : "Start preview"}
              </Button>
            ) : null}
          </div>
        )}
      </div>

      <div className="shipyard-preview-footer" aria-live="polite">
        {picking ? (
          <MousePointerClickIcon size={12} />
        ) : pickerNotice?.startsWith("Element added") ? (
          <CheckIcon size={12} />
        ) : (
          <GlobeIcon size={12} />
        )}
        <span>
          {picking
            ? pickerNotice ||
              "Click elements to attach them to chat. Toggle the picker or press Esc to interact."
            : pickerNotice ||
              (iframeSrc && !issue ? "Preview updates as files change" : "Preview disconnected")}
        </span>
        <span className="shipyard-preview-width">
          {device.width ? `${device.width} px` : "Responsive"}
        </span>
      </div>
    </section>
  );
}
