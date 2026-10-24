import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import ts from "typescript";

const source = await readFile(new URL("../lib/agent-question.ts", import.meta.url), "utf8");
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 } }).outputText;
const { getAgentQuestions, questionAnswerValues, questionFormatError, buildQuestionReply, buildQuestionReject, assertAgentReplyAccepted } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`);

test("native forms map exact field keys and option values, not labels or indexes", () => {
  const data = { channel: "form", questions: [{ key: "theme", id: "wrong-id", question: "Theme?", options: [{ label: "Dark theme", value: "dark" }] }, { key: "features", multiple: true, options: [{ label: "Live preview", value: "preview" }, { label: "Files", value: "files" }] }] };
  assert.deepEqual(buildQuestionReply("f1", data, { 0: ["dark"], 1: ["preview", "files"] }, {}), { requestID: "f1", channel: "form", answer: { theme: "dark", features: ["preview", "files"] } });
});

test("legacy questions preserve ordered answers and label fallback", () => {
  const data = { questions: [{ options: [{ label: "Dark" }] }, { question: "Project name?" }] };
  assert.deepEqual(buildQuestionReply("q1", data, { 0: ["Dark"] }, { 1: "  Shipyard  " }), { requestID: "q1", answers: [["Dark"], ["Shipyard"]] });
});

test("single custom answers replace selected answers; multiselect deduplicates", () => {
  const [single, multiple] = getAgentQuestions({ questions: [{ options: [{ label: "A", value: "a" }] }, { multiple: true, options: [{ label: "A", value: "a" }] }] });
  assert.deepEqual(questionAnswerValues(single, ["a"], "Custom"), ["Custom"]);
  assert.deepEqual(questionAnswerValues(multiple, ["a", "a", "injected"], "a"), ["a"]);
});

test("forms refuse missing/duplicate keys and unsupported types rather than fabricate mappings", () => {
  for (const questions of [[{ id: "not-a-key" }], [{ key: "same" }, { key: "same" }], [{ key: "count", type: "number" }]]) {
    const data = { channel: "form", questions };
    assert.ok(questionFormatError(data, getAgentQuestions(data)));
    assert.throws(() => buildQuestionReply("f1", data, {}, { 0: "value", 1: "value" }));
  }
});

test("required/custom flags are enforced and optional empty native fields omitted", () => {
  const data = { channel: "form", fields: [{ key: "required", custom: false }, { key: "optional", required: false }], questions: [{ key: "required", options: [{ label: "A", value: "a" }] }, { key: "optional" }] };
  assert.throws(() => buildQuestionReply("f1", data, {}, { 0: "not allowed" }), /required/);
  assert.deepEqual(buildQuestionReply("f1", data, { 0: ["a"] }, {}), { requestID: "f1", channel: "form", answer: { required: "a" } });
});

test("native rejects retain form channel without sending fake answers", () => {
  assert.deepEqual(buildQuestionReject("f1", { channel: "form" }), { requestID: "f1", channel: "form" });
  assert.deepEqual(buildQuestionReject("q1", {}), { requestID: "q1" });
});

test("requests only disappear after explicit native acceptance", () => {
  for (const response of [undefined, null, {}, true, { ok: false }, { status: "ok" }]) assert.throws(() => assertAgentReplyAccepted(response), /did not confirm/);
  assert.doesNotThrow(() => assertAgentReplyAccepted({ ok: true }));
});
