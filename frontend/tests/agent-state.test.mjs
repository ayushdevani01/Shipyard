import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import ts from "typescript";

const source = await readFile(new URL("../lib/agent-state.ts", import.meta.url), "utf8");
const compiled = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
}).outputText;
const { initialAgentState, reduceAgentEvent, projectAgentEvents } = await import(
  `data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`
);

function native(seq, type, properties, extra = {}) {
  return { id: `event-${seq}`, seq, type: "agent_event", ts: seq * 100, payload: {
    schema: "shipyard.opencode.v1", provider: "opencode", sessionID: "native-session", event: { type, properties }, ...extra,
  } };
}
function message(seq, info, extra) { return native(seq, "message.updated", { info }, extra); }
function part(seq, value) { return native(seq, "message.part.updated", { part: value }); }
function delta(seq, messageID, partID, value, partType = "text") {
  return native(seq, "message.part.delta", { messageID, partID, field: "text", delta: value, partType });
}
function reduce(events, initial = initialAgentState) { return events.reduce(reduceAgentEvent, initial); }
function deepFreeze(value) {
  if (value && typeof value === "object") { Object.freeze(value); Object.values(value).forEach(deepFreeze); }
  return value;
}

test("canonical attachment metadata survives replay without exposing uploaded contents", () => {
 const state = reduce([{type:"user_message",seq:1,id:"upload",payload:{text:"Review attachment",attachments:[{name:"notes.txt",mime:"text/plain",content:"private-data"}]}}]);
 assert.equal(state.messages[0].attachments[0].name,"notes.txt");
 assert.equal(state.messages[0].attachments[0].content,undefined);
});

test("authoritative empty native plan clears stale simulated plans; new tool updates replace it", () => {
 let state = reduce([native(1,"todo.updated",{todos:[{content:"Fake demo",status:"completed"}]},{demo:true}),native(2,"session.snapshot",{messages:[],todos:[],requests:[],status:"idle"})]);
 assert.deepEqual(state.todos,[]);
 state = reduce([part(3,{id:"t",messageID:"a",type:"tool",tool:"todowrite",state:{status:"completed",metadata:{todos:[{content:"Real task",status:"pending"}]}}})],state);
 assert.equal(state.todos[0].content,"Real task");
});

test("read-only child snapshots include the delegated task without duplicating root user messages", () => {
 const state=reduce([native(1,"session.snapshot",{includeUsers:true,status:"idle",messages:[{info:{id:"u",role:"user",time:{created:1}},parts:[{id:"u:text",type:"text",text:"Read file"}]},{info:{id:"a",role:"assistant",time:{created:2}},parts:[{id:"a:text",type:"text",text:"Done"}]}]})]);
 assert.deepEqual(state.messages.map(item=>item.role),["user","assistant"]);
 assert.deepEqual(content(state),["Read file","Done"]);
});

test("submitted multi-element context survives canonical history replay", () => {
  const elements = [
    {file:"app/page.tsx",line:13,col:8,tag:"h1",text:"Heading"},
    {file:"components/button.tsx",line:10,col:6,tag:"button",text:"Buy"},
  ];
  const frame = {type:"user_message",id:"selected-user",seq:1,ts:100,payload:{text:"Edit both",elements}};
  const state = reduce([frame,frame]);
  assert.equal(state.messages.length,1);
  assert.deepEqual(state.messages[0].selectedElements,elements);
  assert.equal(state.messages[0].parts[0].text,"Edit both");
});

test("native REST snapshot repairs final text and restores pending requests without duplicating user turns", () => {
  const state = reduce([
    { type:"user_message", id:"canonical-user", seq:1, ts:100, payload:{text:"edit"} },
    delta(2,"assistant","assistant:text:0","partial"),
    native(3,"session.snapshot", { status:"idle", messages:[{ info:{ id:"assistant",role:"assistant",time:{created:110,completed:200} }, parts:[{id:"assistant:text:0",type:"text",text:"final"}] }], requests:[{type:"permission.asked",properties:{id:"permission",action:"edit"}}] }),
  ]);
  assert.deepEqual(content(state),["edit","final"]);
  assert.equal(state.requests[0].id,"permission");
  assert.equal(state.status,"idle");
});

test("v2 tool metadata drives real unified patches and completed plans", () => {
  const state = reduce([
    part(1,{id:"edit",messageID:"a",type:"tool",tool:"edit",state:{status:"completed",metadata:{files:[{file:"app/page.tsx",patch:"-old\n+new",additions:1,deletions:1}]}}}),
    part(2,{id:"plan",messageID:"a",type:"tool",tool:"todowrite",state:{status:"completed",input:{todos:[{content:"Edit page",status:"completed"}]}}}),
  ]);
  assert.equal(state.diffs[0].patch,"-old\n+new");
  assert.equal(state.todos[0].status,"completed");
});
function content(state) { return state.messages.map((item) => item.parts.map((value) => value.text).filter(Boolean).join("")); }

test("terminal session state clears pending input and stops unfinished tool spinners", () => {
  const state = reduce([
    part(1,{id:"q",messageID:"a",type:"tool",tool:"question",state:{status:"running"}}),
    native(2,"question.asked",{id:"form",questions:[]}),
    {type:"session_state",seq:3,ts:300,payload:{state:"done"}},
  ]);
  assert.equal(state.requests[0].answered,true);
  assert.equal(state.messages[0].parts[0].state.status,"cancelled");
});

test("native aborted steps stay stopped on reconciliation instead of creating a later failure bubble", () => {
  const state = reduce([message(1,{id:"stopped",role:"assistant",error:{type:"aborted",message:"Step interrupted"},time:{created:100,completed:200}})]);
  assert.equal(state.messages.length,1);
  assert.equal(state.messages[0].interrupted,true);
});

test("live delivery, shuffled persisted replay and reconnect duplication converge", () => {
  const events = [
    { id: "submitted", seq: 1, ts: 100, type: "user_message", payload: { text: "Build a page" } },
    message(2, { id: "native-user", role: "user" }),
    part(3, { id: "user-part", messageID: "native-user", type: "text", text: "Build a page" }),
    message(4, { id: "assistant", role: "assistant", time: { created: 400 }, modelID: "test-model" }),
    delta(5, "assistant", "reason", "Read the project", "reasoning"),
    part(6, { id: "answer", messageID: "assistant", type: "text", text: "I built" }),
    delta(7, "assistant", "answer", " the page."),
    message(8, { id: "assistant", time: { completed: 800 }, tokens: { input: 100, output: 20 } }),
    { id: "done", seq: 9, ts: 900, type: "session_state", payload: { state: "done" } },
  ];
  const live = reduce(events);
  const replay = projectAgentEvents([events[8], events[2], ...events, events[6], events[0]]);
  const reconnected = reduce(events.slice(4), live);
  assert.deepEqual(live, replay);
  assert.deepEqual(reconnected, live);
  assert.deepEqual(live.messages.map((item) => item.role), ["user", "assistant"]);
  assert.equal(live.messages[1].parts[0].type, "reasoning");
  assert.deepEqual(content(live), ["Build a page", "Read the projectI built the page."]);
  assert.equal(live.lastSeq, 9);
});

test("snapshots replace text, deltas append once, and leading reasoning uses partType", () => {
  const first = delta(1, "a", "thought", "Thinking", "reasoning");
  let state = reduce([first, first, delta(2, "a", "thought", " carefully", "reasoning")]);
  assert.equal(state.messages[0].parts[0].type, "reasoning");
  assert.equal(state.messages[0].parts[0].text, "Thinking carefully");
  state = reduce([
    part(3, { id: "thought", messageID: "a", type: "reasoning", text: "Thinking carefully", time: { end: 300 } }),
    delta(4, "a", "thought", ".", "reasoning"),
    part(5, { id: "thought", messageID: "a", type: "reasoning", text: "Full revised thought." }),
  ], state);
  assert.equal(state.messages[0].parts.length, 1);
  assert.equal(state.messages[0].parts[0].text, "Full revised thought.");
  assert.deepEqual(state.messages[0].parts[0].time, { end: 300 });
});

test("tool state upserts preserve arguments and metadata without mutating snapshots", () => {
  const events = deepFreeze([
    part(1, { id: "call", messageID: "a", type: "tool", tool: "bash", callID: "c1", state: { status: "pending", input: { command: "npm test" } } }),
    part(2, { id: "call", messageID: "a", type: "tool", state: { status: "running", title: "Run tests", metadata: { cwd: "app" } } }),
    part(3, { id: "call", messageID: "a", type: "tool", state: { status: "completed", output: "3 tests passed" } }),
  ]);
  const frozen = deepFreeze(reduce(events.slice(0, 1)));
  const state = reduce(events.slice(1), frozen);
  const tool = state.messages[0].parts[0];
  assert.deepEqual(tool.state, { status: "completed", input: { command: "npm test" }, title: "Run tests", metadata: { cwd: "app" }, output: "3 tests passed" });
  assert.equal(tool.tool, "bash");
  assert.equal(tool.callID, "c1");
  assert.equal(frozen.messages[0].parts[0].state.status, "pending");
  assert.equal(events[0].payload.event.properties.part.state.output, undefined);
});

test("partial message updates preserve timestamp, model, completed state and reported usage", () => {
  const state = reduce([
    message(1, { id: "a", role: "assistant", modelID: "model-a", agent: "build", time: { created: 10, completed: 20 }, cost: 0.001, tokens: { total: 129, input: 100, output: 20, reasoning: 4, cache: { read: 5, write: 0 } } }, { demo: true }),
    message(2, { id: "a", tokens: { output: 25, cache: { write: 3 } } }),
    message(3, { id: "a", modelID: null, tokens: null, cost: Infinity, time: { created: "bad" } }),
  ]);
  const result = state.messages[0];
  assert.equal(result.ts, 10);
  assert.equal(result.model, "model-a");
  assert.equal(result.agent, "build");
  assert.equal(result.completed, true);
  assert.equal(result.demo, true);
  assert.equal(result.cost, 0.001);
  assert.deepEqual(result.tokens, { total: 129, input: 100, output: 25, reasoning: 4, cache: { read: 5, write: 3 } });
});

test("late native user metadata removes a phantom assistant and suppresses future user parts", () => {
  const state = reduce([
    { id: "canonical", seq: 1, ts: 100, type: "user_message", payload: { text: "Hello" } },
    delta(2, "native-user", "u", "Hello"),
    message(3, { id: "native-user", role: "user" }),
    part(4, { id: "u", messageID: "native-user", type: "text", text: "Hello again" }),
    delta(5, "native-user", "u", "!"),
    message(6, { id: "native-user", role: "user" }),
    native(7, "message.removed", { messageID: "native-user" }),
    delta(8, "native-user", "u", "stale"),
  ]);
  assert.equal(state.messages.length, 1);
  assert.equal(state.messages[0].id, "canonical");
  assert.deepEqual(state.nativeUserMessageIDs, ["native-user"]);
});

test("native errors render readable system messages for both wire shapes and message failures", () => {
  for (const properties of [{ error: { name: "APIError", data: { message: "Provider unavailable" } } }, { error: { message: "Provider unavailable" } }, { message: "Provider unavailable" }]) {
    const state = reduce([native(1, "session.error", properties)]);
    assert.equal(state.status, "error");
    assert.equal(state.messages[0].role, "system");
    assert.equal(state.messages[0].parts[0].text, "Provider unavailable");
  }
  const info = { id: "a", role: "assistant", tokens: { input: 30 }, error: { data: { message: "Rate limited" } } };
  let state = reduce([message(1, info), message(2, info), native(3, "session.error", { error: { message: "Rate limited" } })]);
  assert.equal(state.messages.filter((value) => value.role === "system").length, 1);
  assert.equal(state.messages[0].tokens.input, 30);
  state = reduce([native(4, "session.status", { status: { type: "busy" } }), native(5, "session.error", { error: { message: "Rate limited" } })], state);
  assert.equal(state.messages.filter((value) => value.role === "system").length, 2, "a new run's repeated error is still surfaced");
});

test("todos and diffs are complete latest snapshots and reject malformed rows", () => {
  const state = reduce([
    native(1, "todo.updated", { todos: [{ id: "one", content: "Read files", status: "in_progress", priority: "high" }] }),
    native(2, "todo.updated", { todos: [null, 1, {}, { id: "one", content: "Read files", status: "completed" }, { content: "Write test" }] }),
    native(3, "session.diff", { diff: [null, { file: "app/page.tsx", before: "old", after: "new", additions: 1, deletions: 1 }, { file: "bad", additions: Infinity, deletions: -2 }, { file: 1 }] }),
  ]);
  assert.deepEqual(state.todos, [{ id: "one", content: "Read files", status: "completed" }, { content: "Write test", status: "pending" }]);
  assert.deepEqual(state.diffs, [{ file: "app/page.tsx", before: "old", after: "new", additions: 1, deletions: 1 }, { file: "bad" }]);
  const cleared = reduce([native(4, "todo.updated", { todos: [] }), native(5, "session.diff", { diff: [] })], state);
  assert.deepEqual(cleared.todos, []);
  assert.deepEqual(cleared.diffs, []);
});

test("part/message removals preserve other turns and remove associated native errors", () => {
  let state = reduce([
    message(1, { id: "a", role: "assistant" }),
    part(2, { id: "p1", messageID: "a", type: "text", text: "One" }),
    part(3, { id: "p2", messageID: "a", type: "text", text: "Two" }),
    message(4, { id: "b", role: "assistant" }),
    message(5, { id: "a", error: { message: "Failed" } }),
    native(6, "message.part.removed", { messageID: "a", partID: "p1" }),
  ]);
  assert.deepEqual(state.messages.find((value) => value.id === "a").parts.map((value) => value.id), ["p2"]);
  state = reduce([native(7, "message.removed", { messageID: "a" })], state);
  assert.deepEqual(state.messages.map((value) => value.id), ["b"]);
});

test("permission and question replies remain answered across repeated request snapshots", () => {
  const state = reduce([
    native(1, "permission.asked", { id: "allow", permission: "bash", patterns: ["npm test"] }),
    native(2, "permission.replied", { requestID: "allow" }),
    native(3, "permission.updated", { id: "allow", title: "Run tests" }),
    native(4, "question.asked", { id: "question", questions: [{ question: "Which theme?" }] }),
    native(5, "question.rejected", { id: "question" }),
  ]);
  assert.equal(state.requests.length, 2);
  assert.equal(state.requests[0].answered, true);
  assert.deepEqual(state.requests[0].data.patterns, ["npm test"]);
  assert.equal(state.requests[1].answered, true);
});

test("malformed and unknown frames cannot poison the cursor, crash, or insert invalid text fields", () => {
  const malformed = [null, false, [], {}, { type: "agent_event", seq: NaN }, { type: "agent_event", seq: Infinity }, { type: "agent_event", seq: -5 }, { type: "agent_event", seq: "99", payload: [] }, native(1, "unknown.new.event", { any: "future" }), native(2, "message.updated", { info: [] }), native(3, "message.part.updated", { part: { id: "p", messageID: "a", type: "text", text: { nope: true }, filename: {}, tool: [], state: [] } }), native(4, "todo.updated", { todos: "bad" }), native(5, "session.diff", { diff: {} }), delta(6, "a", "p", { nope: true }), message(7, { id: "a", tokens: { input: Infinity, output: -1, cache: { read: "bad" } } })];
  const state = reduce(malformed);
  assert.equal(state.lastSeq, 7);
  assert.equal(state.messages.length, 1);
  assert.equal(state.messages[0].parts[0].text, undefined);
  assert.equal(state.messages[0].parts[0].filename, undefined);
  assert.equal(state.messages[0].parts[0].state, undefined);
  assert.equal(state.messages[0].tokens, undefined);
  assert.deepEqual(state.todos, []);
  assert.deepEqual(state.diffs, []);
  assert.doesNotThrow(() => projectAgentEvents(malformed));
});

test("sanitizing native file URLs never mutates original input and retains safe raster data", () => {
  const unsafe = deepFreeze(part(1, { id: "f1", messageID: "a", type: "file", filename: "file.txt", url: "javascript:alert(1)" }));
  const state = reduce([unsafe, part(2, { id: "f2", messageID: "a", type: "file", url: "data:image/png;base64,aGVsbG8=" }), part(3, { id: "f3", messageID: "a", type: "file", url: "https://preview.example.com/file" })]);
  assert.equal(state.messages[0].parts[0].url, undefined);
  assert.equal(unsafe.payload.event.properties.part.url, "javascript:alert(1)");
  assert.equal(state.messages[0].parts[1].url, "data:image/png;base64,aGVsbG8=");
  assert.equal(state.messages[0].parts[2].url, "https://preview.example.com/file");
});

test("native status/idle events update activity and stale sequence frames cannot resurrect removed content", () => {
  let state = reduce([native(1, "session.status", { status: { type: "busy" } }), part(2, { id: "p", messageID: "a", type: "text", text: "Temporary" })]);
  assert.equal(state.status, "running");
  state = reduce([native(3, "message.removed", { messageID: "a" }), part(2, { id: "p", messageID: "a", type: "text", text: "Stale" }), native(4, "session.idle", {})], state);
  assert.equal(state.status, "idle");
  assert.deepEqual(state.messages, []);
});
