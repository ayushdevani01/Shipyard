import type { AgentPart } from "./agent-state";

function record(value: unknown): Record<string, unknown> {
  return value && typeof value === "object" && !Array.isArray(value)
    ? value as Record<string, unknown>
    : {};
}

function string(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function contentText(value: unknown): string {
  if (!Array.isArray(value)) return "";
  return value.map((item) => {
    const part = record(item);
    return part.type === "text" ? string(part.text) : "";
  }).filter(Boolean).join("\n");
}

/** Decode only the native transport wrapper; result text remains untrusted Markdown. */
export function subagentResult(value: string): string {
  let result = value.trim();
  if (result.startsWith("{") && result.length <= 256 * 1024) {
    try {
      const data = record(JSON.parse(result));
      result = string(data.output) || string(data.result) || string(data.text) || contentText(data.content) || result;
    } catch { /* Partial streamed JSON is retained until the next snapshot. */ }
  }
  const wrapped = /^<subagent\b[^>]*>\s*([\s\S]*?)\s*<\/subagent>$/.exec(result);
  return wrapped ? wrapped[1].trim() : result;
}

export function isSubagentPart(part: AgentPart): boolean {
  return ["subtask", "agent"].includes(part.type) ||
    (part.type === "tool" && ["subagent", "task"].includes(part.tool ?? ""));
}

export function subagentView(part: AgentPart) {
  const state = record(part.state);
  const input = record(state.input);
  const metadata = record(state.metadata);
  const status = string(state.status) || string(part.status);
  const childStatus = string(metadata.status);
  const failed = [status, childStatus].some((item) => ["error", "failed"].includes(item));
  const stopped = [status, childStatus].some((item) => ["cancelled", "canceled", "interrupted", "aborted"].includes(item));
  const busy = !failed && !stopped && (["pending", "running", "streaming"].includes(status) || ["pending", "running"].includes(childStatus));
  const completed = !failed && !stopped && !busy && [status, childStatus].some((item) => ["completed", "success", "succeeded"].includes(item));
  const error = string(state.error) || string(record(state.error).message) || string(record(record(state.error).data).message);
  const rawOutput = string(state.output) || contentText(state.content);
  return {
    title: string(input.description) || string(part.description) || string(state.title) || "Subagent task",
    agent: string(input.agent) || string(input.subagent_type) || string(part.agent) || "Subagent",
    prompt: string(input.prompt) || string(part.prompt),
    sessionID: string(metadata.sessionID) || string(metadata.sessionId) || string(metadata.session_id),
    result: subagentResult(failed ? error || rawOutput : rawOutput),
    busy, failed, stopped, completed,
    label: failed ? "Failed" : stopped ? "Stopped" : busy ? status === "pending" ? "Queued" : "Running" : completed ? "Done" : "Delegated",
    details: { input, metadata, output: rawOutput, ...(error ? { error } : {}) },
  };
}
