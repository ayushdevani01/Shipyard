import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import ts from "typescript";

async function loadModule(path) {
  const source = await readFile(new URL(path, import.meta.url), "utf8");
  const compiled = ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.ESNext,
      target: ts.ScriptTarget.ES2020,
    },
  }).outputText;
  return import(
    `data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`
  );
}
const { appendStreamEvent, SessionWebSocket, MAX_LOG_EVENTS } =
  await loadModule("../lib/ws.ts");
const { parseElementClick } = await loadModule("../lib/element.ts");

test("history replay sorts and deduplicates persisted events", () => {
  const make = (seq) => ({
    id: `e${seq}`,
    seq,
    type: "user_message",
    payload: { text: "hello" },
    ts: seq,
  });
  let events = appendStreamEvent([], make(2));
  events = appendStreamEvent(events, make(1));
  events = appendStreamEvent(events, make(2));
  assert.deepEqual(
    events.map((event) => event.seq),
    [1, 2],
  );
  for (let seq = 3; seq <= MAX_LOG_EVENTS + 50; seq++)
    events = appendStreamEvent(events, make(seq));
  assert.equal(events.length, MAX_LOG_EVENTS);
});

test("WebSocket reconnect resumes after the received cursor without URL credentials", () => {
  const sockets = [];
  globalThis.WebSocket = class {
    constructor(url) {
      this.url = new URL(url);
      sockets.push(this);
    }
    close() {}
  };
  const client = new SessionWebSocket(
    "ws://127.0.0.1:3100/api/v1/sessions/p1/ws",
    () => {},
  );
  client.connect();
  assert.equal(sockets[0].url.searchParams.get("after"), "0");
  sockets[0].onmessage({
    data: JSON.stringify({ seq: 7, id: "e7", type: "user_message" }),
  });
  client.reconnect();
  assert.equal(sockets[1].url.searchParams.get("after"), "7");
  assert.equal(sockets[1].url.searchParams.has("token"), false);
  client.disconnect();
});

test("picker accepts source locations but rejects traversal and malformed coordinates", () => {
  const valid = {
    type: "shipyard:element_click",
    file: "app/page.tsx",
    line: 12,
    col: 5,
    tag: "BUTTON",
  };
  assert.deepEqual(parseElementClick(valid), {
    file: "app/page.tsx",
    line: 12,
    col: 5,
    tag: "button",
  });
  for (const patch of [
    { file: "../secret" },
    { file: "app/../../secret" },
    { file: "/etc/passwd" },
    { file: "C:\\secret" },
    { file: "file\nInjected prompt" },
    { line: 0 },
    { col: -1 },
    { line: 1.5 },
    { line: Infinity },
    { tag: "button onclick=x" },
    { type: "untrusted" },
  ]) {
    assert.equal(
      parseElementClick({ ...valid, ...patch }),
      null,
      JSON.stringify(patch),
    );
  }
});

test("HTTP event feed recovers backlog and live completion after a failed request", async () => {
  const { EVENT_PAGE_SIZE, watchSessionEvents } = await loadModule("../lib/session-feed.ts");
  const requests = [];
  const states = [];
  const pages = [];
  let complete;
  const completed = new Promise((resolve) => { complete = resolve; });
  const event = (seq, type = "agent_event") => ({ seq, type, ts: seq, payload: {} });
  const feed = watchSessionEvents(
    async (cursor) => {
      requests.push(cursor);
      if (cursor === 0) {
        return { events: Array.from({ length: EVENT_PAGE_SIZE }, (_, i) => event(i + 1)), running: true };
      }
      if (requests.length === 2) throw new TypeError("proxy unavailable");
      return { events: [event(cursor), event(cursor + 1, "session_state")], running: false };
    },
    (page, caughtUp) => {
      pages.push({ seqs: page.events.map(({ seq }) => seq), caughtUp, running: page.running });
      if (caughtUp) complete();
    },
    (status) => {
      states.push(status);
      if (status === "reconnecting") queueMicrotask(() => feed.refresh());
    },
  );
  try {
    await completed;
    assert.deepEqual(requests, [0, EVENT_PAGE_SIZE, EVENT_PAGE_SIZE]);
    assert.deepEqual(states, ["connecting", "open", "reconnecting", "open"]);
    assert.equal(pages[0].caughtUp, false);
    assert.deepEqual(pages[1], { seqs: [EVENT_PAGE_SIZE + 1], caughtUp: true, running: false });
  } finally {
    feed.close();
  }
});

test("a poll that began before a prompt refresh cannot apply a stale idle response", async () => {
  const { watchSessionEvents } = await loadModule("../lib/session-feed.ts");
  const pending = [];
  const pages = [];
  const feed = watchSessionEvents(
    (_cursor, signal) => new Promise((resolve) => pending.push({ resolve, signal })),
    (page) => pages.push(page.running),
    () => {},
  );
  try {
    feed.refresh();
    assert.equal(pending[0].signal.aborted, true);
    pending[1].resolve({ events: [], running: true });
    pending[0].resolve({ events: [], running: false });
    await Promise.resolve();
    assert.deepEqual(pages, [true]);
  } finally {
    feed.close();
  }
});
