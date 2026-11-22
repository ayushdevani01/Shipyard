import type { StreamEvent } from "./types";

export type EventPage = { events: StreamEvent[]; running?: boolean };
type FeedStatus = "connecting" | "open" | "reconnecting" | "error";
export const EVENT_PAGE_SIZE = 100;

export function watchSessionEvents(
  readPage: (after: number, signal: AbortSignal) => Promise<EventPage>,
  onPage: (page: EventPage, caughtUp: boolean) => void,
  onStatus: (status: FeedStatus) => void,
) {
  let cursor = 0;
  let active = false;
  let failures = 0;
  let closed = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let request: AbortController | undefined;

  async function poll() {
    if (closed) return;
    const controller = new AbortController();
    request = controller;
    const timeout = setTimeout(() => controller.abort(), 12_000);
    try {
      const page = await readPage(cursor, controller.signal);
      if (closed || request !== controller) return;
      const events = page.events.filter((event) => typeof event.seq === "number" && event.seq > cursor);
      const next = events.reduce((last, event) => Math.max(last, event.seq ?? 0), cursor);
      const caughtUp = page.events.length < EVENT_PAGE_SIZE || next === cursor;
      onPage({ ...page, events }, caughtUp);
      cursor = next;
      active = page.running ?? active;
      failures = 0;
      onStatus("open");
      timer = setTimeout(poll, caughtUp ? (active ? 1500 : 5000) : 0);
    } catch (error) {
      if (closed || request !== controller) return;
      const http = error as { status?: number; retryAfter?: number } | undefined;
      if (http?.status === 401 || http?.status === 403 || http?.status === 404) {
        onStatus("error");
        return;
      }
      failures++;
      onStatus("reconnecting");
      const delay = Math.min(30_000, 1000 * 2 ** failures);
      timer = setTimeout(poll, Math.max(delay, (http?.retryAfter ?? 0) * 1000));
    } finally {
      clearTimeout(timeout);
      if (request === controller) request = undefined;
    }
  }

  function refresh() {
    if (closed) return;
    clearTimeout(timer);
    request?.abort();
    void poll();
  }

  onStatus("connecting");
  refresh();
  return {
    refresh,
    close() {
      closed = true;
      clearTimeout(timer);
      request?.abort();
    },
  };
}
