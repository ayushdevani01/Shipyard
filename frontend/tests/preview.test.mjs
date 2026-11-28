import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import { test } from "node:test";
import ts from "typescript";

const require = createRequire(import.meta.url);
async function loadSource(path, transform = (source) => source) {
  let source = transform(await readFile(new URL(path, import.meta.url), "utf8"));
  source = source.replace("from 'react'", `from '${pathToFileURL(require.resolve("react")).href}'`);
  const compiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
  }).outputText;
  return import(`data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`);
}
const { previewOrigin, previewSource, previewPoint, isPreviewMessage, parseElementClick, addElementSelection, elementKey, MAX_SELECTED_ELEMENTS } = await loadSource("../lib/element.ts");
const { toRelativePath, parseLocator } = await loadSource("../../templates/nextjs-postgres/components/element-click-bridge.tsx");
const { openPreviewTab } = await loadSource("../lib/preview-window.ts");

test("new-tab previews reserve a fresh ticket after opening the popup synchronously", async () => {
  const events = [];
  const popup = { opener: {}, closed: false, location: { replace: url => events.push(url) }, close() { this.closed = true; } };
  const browser = { open(url) { events.push(url); return popup; } };
  await openPreviewTab(async () => { events.push("request-ticket"); return "https://preview.example.com/p/one/?ticket=fresh"; }, "https://preview.example.com", browser);
  assert.deepEqual(events, ["about:blank", "request-ticket", "https://preview.example.com/p/one/?ticket=fresh"]);
  assert.equal(popup.opener, null);
});

test("new-tab preview failures close the blank tab and reject unsafe addresses", async () => {
  for (const target of ["javascript:alert(1)", "https://evil.example.com/p/one/"]) {
    const popup = { opener: {}, closed: false, location: { replace() { assert.fail("unsafe navigation"); } }, close() { this.closed = true; } };
    await assert.rejects(openPreviewTab(async () => target, "https://preview.example.com", { open: () => popup }));
    assert.equal(popup.closed, true);
  }
  await assert.rejects(openPreviewTab(async () => { assert.fail("no ticket needed for a blocked popup"); }, "https://preview.example.com", { open: () => null }), /Allow popups/);
});

test("preview embeds use a separate trusted HTTP origin and preserve their ticket", () => {
  const source = new URL(previewSource("http://127.0.0.1:8089/p/one?ticket=secret", "http://127.0.0.1:3100"));
  assert.equal(source.searchParams.get("ticket"), "secret");
  assert.equal(source.searchParams.get("parentOrigin"), "http://127.0.0.1:3100");
  assert.equal(previewSource("http://localhost:3100/generated", "http://localhost:3100"), null);
  for (const value of ["javascript:alert(1)", "data:text/html,x", "https://user:pass@example.com/", "not a url"]) {
    assert.equal(previewOrigin(value), null);
  }
  assert.equal(previewSource("https://preview.example.com", "https://app.example.com/path"), null);
});

test("picker events require both the actual iframe window and its exact origin", () => {
  const source = {};
  const event = { source, origin: "https://preview.example.com" };
  assert.equal(isPreviewMessage(event, source, "https://preview.example.com/p/one"), true);
  assert.equal(isPreviewMessage(event, {}, "https://preview.example.com/p/one"), false);
  assert.equal(isPreviewMessage({ ...event, origin: "https://preview.example.com.evil.test" }, source, "https://preview.example.com"), false);
  assert.equal(isPreviewMessage(event, source, undefined), false);
  assert.equal(isPreviewMessage(event, null, "https://preview.example.com"), false);
});

test("picker coordinates use the iframe viewport and reject points outside it", () => {
  const rect = { left: 100, top: 50, width: 400, height: 300 };
  const viewport = { width: 800, height: 600 };
  assert.deepEqual(previewPoint(200, 125, rect, viewport), { x: 200, y: 150 });
  assert.deepEqual(previewPoint(100, 50, rect, viewport), { x: 0, y: 0 });
  for (const [x, y] of [[99, 50], [500, 50], [100, 350], [NaN, 100], [100, Infinity]]) {
    assert.equal(previewPoint(x, y, rect, viewport), null);
  }
  assert.equal(previewPoint(100, 50, { ...rect, width: 0 }, viewport), null);
});

test("multiple selections preserve order, deduplicate and enforce a bounded draft", () => {
  const heading = { file: "app/page.tsx", line: 12, col: 5, tag: "h1", text: "Heading" };
  const button = { ...heading, tag: "button", line: 20, text: "Buy" };
  let selections = addElementSelection([], heading);
  selections = addElementSelection(selections, button);
  assert.equal(addElementSelection(selections, { ...heading }), selections);
  assert.deepEqual(selections, [heading, button]);
  assert.notEqual(elementKey(button), elementKey({ ...button, text: "Another card" }), "repeated components retain their rendered text identity");
  while (selections.length < MAX_SELECTED_ELEMENTS) selections = addElementSelection(selections, { ...heading, line: 30 + selections.length });
  assert.equal(addElementSelection(selections, { ...heading, line: 100 }), selections);
});

test("source mapping strips only an exact project root, never guesses an unknown source", () => {
  assert.equal(toRelativePath("/workspace/project/src/app/page.tsx", "/workspace/project"), "src/app/page.tsx");
  assert.equal(toRelativePath("D:\\Work\\Project\\app\\page.tsx", "d:\\work\\project"), "app/page.tsx");
  assert.equal(toRelativePath("app/page.tsx", undefined), "app/page.tsx");
  for (const value of ["/somewhere/else/app/page.tsx", "/workspace/project-other/app/page.tsx", "../secret.ts", "app/../secret.ts", "C:/elsewhere/components/button.tsx", "node_modules/package/button.tsx", "app/./page.tsx"]) {
    assert.equal(toRelativePath(value, "/workspace/project"), null, value);
  }
  assert.deepEqual(parseLocator("/workspace/project/app/page.tsx:12:5", "/workspace/project"), { file: "app/page.tsx", line: 12, col: 5 });
  assert.equal(parseLocator("app/page.tsx:0:1"), null);
  assert.equal(parseLocator("app/page.tsx:999999999999999999:1"), null);
});

test("element payload coordinates are decimal positions and paths are normalized", () => {
  const payload = { type: "shipyard:element_click", file: "app\\page.tsx", line: "12", col: "5", tag: "H1" };
  assert.equal(parseElementClick(payload)?.file, "app/page.tsx");
  for (const change of [{ line: "0x12" }, { col: " 5 " }, { file: "app/./page.tsx" }, { file: "app//page.tsx" }]) {
    assert.equal(parseElementClick({ ...payload, ...change }), null);
  }
});

test("preview bridge validates parent messages and only intercepts clicks in selection mode", async () => {
  const saved = { window: globalThis.window, document: globalThis.document, Element: globalThis.Element };
  const listeners = new Map();
  const sent = [];
  let overlay;
  let cleanup;
  class FakeElement {
    constructor(tag = "div", locator) { this.tagName = tag.toUpperCase(); this.locator = locator; this.style = {}; this.isConnected = true; this.textContent = "Save changes"; }
    setAttribute(name, value) { (this.attributes ??= {})[name] = value; }
    attachShadow() { return { append() {} }; }
    append() {}
    remove() { this.removed = true; }
    addEventListener() {}
    removeEventListener() {}
    getAttribute() { return this.locator ?? null; }
    closest() { return this.locator ? this : null; }
    getBoundingClientRect() { return { left: 10, top: 40, width: 100, height: 30 }; }
  }
  const parent = { postMessage: (data, origin) => sent.push({ data, origin }) };
  globalThis.Element = FakeElement;
  globalThis.window = {
    parent,
    location: { search: "?parentOrigin=https%3A%2F%2Fapp.example.com" },
    innerWidth: 800,
    innerHeight: 600,
    addEventListener: (type, handler) => listeners.set(type, handler),
    removeEventListener: (type) => listeners.delete(type),
  };
  globalThis.document = {
    createElement: () => new FakeElement(),
    body: { append: (element) => { overlay = element; } },
    documentElement: new FakeElement(),
    elementFromPoint: () => pointTarget,
  };
  let pointTarget;
  globalThis.__previewUseEffect = (callback) => { cleanup = callback(); };
  try {
    const { ElementClickBridge } = await loadSource("../../templates/nextjs-postgres/components/element-click-bridge.tsx", (source) => source.replace("import { useEffect } from 'react';", "const useEffect = globalThis.__previewUseEffect;"));
    ElementClickBridge();
    assert.equal(sent[0].data.type, "shipyard:picker_ready");
    assert.equal(sent[0].data.pointSelection, true);
    assert.equal(sent[0].origin, "https://app.example.com");
    const target = new FakeElement("button", "app/page.tsx:12:5");
    let intercepted = 0;
    const click = { target, preventDefault: () => intercepted++, stopPropagation() {}, stopImmediatePropagation() {} };
    const message = (patch = {}) => listeners.get("message")({ source: parent, origin: "https://app.example.com", data: { type: "shipyard:picker", enabled: true }, ...patch });
    message({ origin: "https://evil.example.com" });
    message({ source: {} });
    listeners.get("click")(click);
    assert.equal(intercepted, 0);
    message();
    listeners.get("mousemove")({ target });
    assert.deepEqual(target.style, {}, "the highlight must not mutate app element styles");
    listeners.get("click")(click);
    assert.equal(intercepted, 1);
    assert.deepEqual(sent.at(-1), { origin: "https://app.example.com", data: { type: "shipyard:element_click", file: "app/page.tsx", line: 12, col: 5, tag: "button", text: "Save changes" } });
    listeners.get("click")(click);
    assert.equal(intercepted, 1, "selection returns to normal interaction after a mapped click");
    message();
    listeners.get("click")({ ...click, target: new FakeElement("span") });
    assert.equal(sent.at(-1).data.code, "source_unavailable");
    listeners.get("keydown")({ key: "Escape", preventDefault() {} });
    assert.deepEqual(sent.at(-1).data, { type: "shipyard:picker_state", enabled: false });
    const point = (patch = {}) => listeners.get("message")({ source: parent, origin: "https://app.example.com", data: { type: "shipyard:picker_point", action: "select", x: 50, y: 60 }, ...patch });
    pointTarget = target;
    const before = sent.length;
    point();
    assert.equal(sent.length, before, "Interact mode must ignore forwarded picker clicks");
    message();
    assert.equal(overlay.attributes["data-picker-mode"], "select");
    const beforeHover = intercepted;
    point({ data: { type: "shipyard:picker_point", action: "move", x: 50, y: 60 } });
    assert.equal(intercepted, beforeHover, "forwarded hover must not activate application controls");
    point({ data: { type: "shipyard:picker_point", action: "leave" } });
    const active = sent.length;
    point({ origin: "https://evil.example.com" });
    point({ source: {} });
    for (const data of [{ x: -1, y: 10 }, { x: 800, y: 10 }, { x: 10, y: Infinity }, { x: "10", y: 10 }]) {
      point({ data: { type: "shipyard:picker_point", action: "select", ...data } });
    }
    assert.equal(sent.length, active, "untrusted and invalid coordinates must be ignored");
    point();
    assert.equal(sent.at(-1).data.type, "shipyard:element_click");
    assert.equal(sent.at(-1).data.file, "app/page.tsx");
    assert.equal(overlay.attributes["data-picker-mode"], "interact");
    message({ data: { type: "shipyard:picker", enabled: true, multiple: true } });
    const selectedBefore = sent.filter((event) => event.data.type === "shipyard:element_click").length;
    point();
    pointTarget = new FakeElement("h1", "app/page.tsx:4:3");
    point();
    assert.equal(sent.filter((event) => event.data.type === "shipyard:element_click").length, selectedBefore + 2);
    assert.equal(overlay.attributes["data-picker-mode"], "select", "multi-select stays active after each click");
    listeners.get("keydown")({ key: "Escape", preventDefault() {} });
    assert.equal(overlay.attributes["data-picker-mode"], "interact");
    cleanup();
    assert.equal(overlay.removed, true);
    assert.equal(listeners.size, 0);
  } finally {
    Object.assign(globalThis, saved);
    delete globalThis.__previewUseEffect;
  }
});
