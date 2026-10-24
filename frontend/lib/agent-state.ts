import type { ElementContext, StreamEvent } from "./types";

export type AgentPart = {
  id: string;
  type: string;
  text?: string;
  tool?: string;
  callID?: string;
  filename?: string;
  url?: string;
  state?: {
    status?: string;
    title?: string;
    input?: Record<string, unknown>;
    output?: string;
    error?: string;
    metadata?: Record<string, unknown>;
  };
  [key: string]: unknown;
};
export type AgentMessage = {
  id: string;
  role: "user" | "assistant" | "system";
  parts: AgentPart[];
  ts: number;
  demo?: boolean;
  model?: string;
  agent?: string;
  tokens?: {
    total?: number;
    input?: number;
    output?: number;
    reasoning?: number;
    cache?: { read?: number; write?: number };
  };
  cost?: number;
  completed?: boolean;
  interrupted?: boolean;
  selectedElements?: ElementContext[];
  attachments?: { name: string; mime?: string; path?: string }[];
};
export type AgentRequest = {
  id: string;
  type: "permission" | "question";
  data: Record<string, unknown>;
  answered?: boolean;
};
export type AgentState = {
  messages: AgentMessage[];
  todos: { id?: string; content: string; status: string; priority?: string }[];
  diffs: {
    file: string;
    patch?: string;
    before?: string;
    after?: string;
    additions?: number;
    deletions?: number;
  }[];
  requests: AgentRequest[];
  nativeUserMessageIDs: string[];
  lastSeq: number;
  seen: string[];
  status: string;
  usage?: { tokens?: AgentMessage["tokens"]; cost?: number };
};
export const initialAgentState: AgentState = {
  messages: [],
  todos: [],
  diffs: [],
  requests: [],
  nativeUserMessageIDs: [],
  lastSeq: 0,
  seen: [],
  status: "idle",
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}
function record(value: unknown): Record<string, unknown> {
  return isRecord(value) ? value : {};
}
function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}
function nonnegative(value: unknown): value is number {
  return typeof value === "number" && Number.isFinite(value) && value >= 0;
}
function sequence(value: unknown): number {
  return nonnegative(value) && Number.isSafeInteger(value) ? value : 0;
}

function upsertMessage(
  state: AgentState,
  id: string,
  patch: Partial<AgentMessage>,
): AgentState {
  const index = state.messages.findIndex((message) => message.id === id);
  const messages = state.messages.slice();
  if (index < 0)
    messages.push({ id, role: "assistant", parts: [], ts: 0, ...patch });
  else messages[index] = { ...messages[index], ...patch };
  if (index < 0 || patch.ts !== undefined) messages.sort((a, b) => a.ts - b.ts);
  return { ...state, messages };
}

function upsertPart(
  state: AgentState,
  messageID: string,
  part: AgentPart,
  delta = false,
): AgentState {
  if (!messageID || !part.id || state.nativeUserMessageIDs.includes(messageID))
    return state;
  const current = state.messages.find((message) => message.id === messageID);
  const parts = current?.parts.slice() ?? [];
  const index = parts.findIndex((item) => item.id === part.id);
  if (index < 0) parts.push(part);
  else {
    const previous = parts[index];
    const toolState = part.state
      ? { ...previous.state, ...part.state }
      : undefined;
    if (toolState && part.state?.status && part.state.status !== "error")
      delete toolState.error;
    parts[index] = {
      ...previous,
      ...part,
      ...(toolState ? { state: toolState } : {}),
      ...(delta ? { text: (previous.text ?? "") + (part.text ?? "") } : {}),
    };
  }
  return deriveActivity(upsertMessage(state, messageID, { parts }), part);
}

function deriveActivity(state: AgentState, part: AgentPart): AgentState {
  if (part.type !== "tool") return state;
  const metadata = record(part.state?.metadata);
  if (Array.isArray(metadata.files)) {
    const diffs = new Map(state.diffs.map((diff) => [diff.file, diff]));
    for (const value of metadata.files.filter(isRecord)) {
      if (text(value.file) && typeof value.patch === "string")
        diffs.set(text(value.file), {
          file: text(value.file),
          patch: value.patch,
          ...(nonnegative(value.additions)
            ? { additions: value.additions }
            : {}),
          ...(nonnegative(value.deletions)
            ? { deletions: value.deletions }
            : {}),
        });
    }
    state = { ...state, diffs: [...diffs.values()] };
  }
  const todos = metadata.todos ?? record(part.state?.input).todos;
  if (
    part.tool === "todowrite" &&
    part.state?.status === "completed" &&
    Array.isArray(todos)
  ) {
    state = {
      ...state,
      todos: todos
        .filter(isRecord)
        .filter((todo) => text(todo.content))
        .map((todo) => ({
          content: text(todo.content),
          status: text(todo.status) || "pending",
        })),
    };
  }
  return state;
}

function errorText(value: unknown): string {
  if (typeof value === "string") return value;
  const error = record(value);
  return (
    text(record(error.data).message) || text(error.message) || text(error.name)
  );
}

function reportError(
  state: AgentState,
  id: string,
  message: string,
  ts: number,
  demo: boolean,
): AgentState {
  const last = state.messages.at(-1);
  if (
    state.status === "error" &&
    last?.role === "system" &&
    last.parts.some((part) => part.type === "text" && part.text === message)
  )
    return state;
  return upsertMessage({ ...state, status: "error" }, id, {
    role: "system",
    ts,
    demo,
    parts: [{ id, type: "text", text: message }],
  });
}

function normalizeTokens(
  value: unknown,
  previous?: AgentMessage["tokens"],
): AgentMessage["tokens"] {
  if (!isRecord(value)) return undefined;
  const tokens = { ...previous };
  for (const key of ["total", "input", "output", "reasoning"] as const) {
    if (nonnegative(value[key])) tokens[key] = value[key];
  }
  if (isRecord(value.cache)) {
    const cache = { ...previous?.cache };
    for (const key of ["read", "write"] as const) {
      if (nonnegative(value.cache[key])) cache[key] = value.cache[key];
    }
    if (Object.keys(cache).length) tokens.cache = cache;
  }
  return Object.keys(tokens).length ? tokens : undefined;
}

function normalizePart(
  value: Record<string, unknown>,
  previous?: AgentPart,
): AgentPart {
  const part: AgentPart = {
    ...value,
    id: text(value.id),
    type: text(value.type) || previous?.type || "unknown",
  };
  for (const key of ["text", "tool", "callID", "filename", "url"] as const) {
    if (typeof value[key] !== "string") delete part[key];
  }
  if (part.type === "file" && part.url) {
    try {
      const url = new URL(part.url);
      if (
        !["http:", "https:"].includes(url.protocol) ||
        url.username ||
        url.password
      )
        delete part.url;
    } catch {
      delete part.url;
    }
    if (/^data:image\/(png|jpeg|gif|webp|avif);base64,/i.test(text(value.url)))
      part.url = text(value.url);
  }
  delete part.state;
  if (isRecord(value.state)) {
    const source = value.state;
    const state: NonNullable<AgentPart["state"]> = {};
    for (const key of ["status", "title", "output"] as const) {
      if (typeof source[key] === "string") state[key] = source[key];
    }
    const error = errorText(source.error);
    if (error) state.error = error;
    if (
      ["aborted", "cancelled", "canceled"].includes(
        text(record(source.error).type),
      )
    )
      state.status = "cancelled";
    if (isRecord(source.input)) state.input = { ...source.input };
    if (isRecord(source.metadata)) state.metadata = { ...source.metadata };
    part.state = state;
  }
  return part;
}

// Persisted replay and live frames use the same projection. Snapshots replace text;
// deltas append, and transport sequence numbers make reconnect replay idempotent.
export function reduceAgentEvent(
  previous: AgentState,
  frame: StreamEvent,
): AgentState {
  if (!isRecord(frame) || typeof frame.type !== "string") return previous;
  const frameID = text(frame.id);
  const seq = sequence(frame.seq);
  if (frameID && previous.seen.includes(frameID)) return previous;
  if (seq && seq <= previous.lastSeq) return previous;
  let state: AgentState = {
    ...previous,
    lastSeq: Math.max(previous.lastSeq, seq),
    seen: frameID ? [...previous.seen.slice(-2047), frameID] : previous.seen,
  };
  const payload = record(frame.payload);
  const ts = nonnegative(frame.ts) ? frame.ts : 0;
  const key = frameID || `legacy-${seq || ts}-${previous.messages.length}`;
  if (frame.type === "session_state") {
    const status = text(payload.state);
    if (!status) return state;
    if (status === "done" || status === "error") {
      state = {
        ...state,
        requests: state.requests.map((request) => ({
          ...request,
          answered: true,
        })),
        messages: state.messages.map((message) => ({
          ...message,
          parts: message.parts.map((part) =>
            ["running", "pending", "streaming"].includes(
              part.state?.status ?? "",
            )
              ? { ...part, state: { ...part.state, status: "cancelled" } }
              : part,
          ),
        })),
      };
    }
    return { ...state, status };
  }
  if (
    ["user_message", "agent_message", "agent_thinking", "error"].includes(
      frame.type,
    )
  ) {
    const value = text(payload.text);
    if (!value) return state;
    if (frame.type === "error")
      return reportError(state, key, value, ts, payload.demo === true);
    return upsertMessage(state, key, {
      role: frame.type === "user_message" ? "user" : "assistant",
      attachments:
        frame.type === "user_message" && Array.isArray(payload.attachments)
          ? payload.attachments
              .filter(isRecord)
              .slice(0, 12)
              .map((file) => ({
                name: text(file.name) || text(file.path) || "Attached file",
                mime: text(file.mime),
                path: text(file.path),
              }))
          : undefined,
      selectedElements:
        frame.type === "user_message"
          ? (Array.isArray(payload.elements) && payload.elements.length
              ? payload.elements
              : payload.element
                ? [payload.element]
                : []
            )
              .slice(0, 10)
              .flatMap((value) => {
                const el = record(value);
                const file = text(el.file),
                  tag = text(el.tag);
                return file &&
                  !/(^\/|:|(^|\/)\.{1,2}(\/|$)|\/\/|[\r\n\0])/.test(file) &&
                  /^[a-zA-Z][a-zA-Z0-9-]{0,63}$/.test(tag) &&
                  sequence(el.line) > 0 &&
                  sequence(el.col) > 0
                  ? [
                      {
                        file,
                        line: sequence(el.line),
                        col: sequence(el.col),
                        tag,
                        text: text(el.text).slice(0, 500),
                      },
                    ]
                  : [];
              })
          : undefined,
      ts,
      parts: [
        {
          id: key,
          type: frame.type === "agent_thinking" ? "reasoning" : "text",
          text: value,
        },
      ],
    });
  }
  if (frame.type !== "agent_event" || payload.schema !== "shipyard.opencode.v1")
    return state;
  const event = record(payload.event);
  const props = record(event.properties);
  const type = text(event.type);
  const demo = payload.demo === true;
  if (type === "session.snapshot") {
    // A native snapshot is authoritative; simulated demo plans must not survive it.
    if (Array.isArray(props.todos)) state = { ...state, todos: [] };
    for (const value of Array.isArray(props.messages) ? props.messages : []) {
      const message = record(value),
        info = record(message.info),
        id = text(info.id);
      const current = state.messages.find((item) => item.id === id);
      if (id && props.includeUsers === true && info.role === "user") {
        state = upsertMessage(state, id, {
          role: "user",
          ts: sequence(record(info.time).created) || ts,
          parts: (Array.isArray(message.parts) ? message.parts : [])
            .filter(isRecord)
            .map((part) => normalizePart(part)),
        });
        continue;
      }
      const completed = nonnegative(record(info.time).completed);
      if (!id || (props.status === "running" && current && !completed))
        continue;
      state = reduceAgentEvent(state, {
        type: "agent_event",
        ts,
        payload: {
          schema: "shipyard.opencode.v1",
          event: { type: "message.updated", properties: { info } },
        },
      });
      const parts = (Array.isArray(message.parts) ? message.parts : [])
        .filter(isRecord)
        .map((part) => {
          const normalized = normalizePart(part);
          if (
            state.messages.find((item) => item.id === id)?.interrupted &&
            normalized.type === "tool" &&
            normalized.state?.status !== "completed"
          ) {
            return {
              ...normalized,
              state: { ...normalized.state, status: "cancelled" },
            };
          }
          return normalized;
        });
      state = upsertMessage(state, id, { parts });
      for (const part of parts) state = deriveActivity(state, part);
    }
    const requests: AgentRequest[] = [];
    for (const value of Array.isArray(props.requests) ? props.requests : []) {
      const event = record(value),
        data = record(event.properties),
        id = text(data.id);
      if (
        !id ||
        !["permission.asked", "question.asked"].includes(text(event.type))
      )
        continue;
      requests.push({
        id,
        type: event.type === "question.asked" ? "question" : "permission",
        data,
      });
    }
    state = { ...state, requests, status: text(props.status) || state.status };
    if (Array.isArray(props.todos))
      state = reduceAgentEvent(state, {
        type: "agent_event",
        ts,
        payload: {
          schema: "shipyard.opencode.v1",
          event: { type: "todo.updated", properties: { todos: props.todos } },
        },
      });
  } else if (type === "message.updated") {
    const info = record(props.info);
    const id = text(info.id);
    if (!id) return state;
    // Shipyard owns the canonical submitted user turn. Suppress its native copy,
    // including late parts and a placeholder created before role metadata arrived.
    if (info.role === "user")
      return {
        ...state,
        nativeUserMessageIDs: state.nativeUserMessageIDs.includes(id)
          ? state.nativeUserMessageIDs
          : [...state.nativeUserMessageIDs, id],
        messages: state.messages.filter((message) => message.id !== id),
      };
    if (state.nativeUserMessageIDs.includes(id)) return state;
    const current = state.messages.find((message) => message.id === id);
    const time = record(info.time);
    const patch: Partial<AgentMessage> = {};
    if (info.role === "assistant" || info.role === "system")
      patch.role = info.role;
    if (nonnegative(time.created)) patch.ts = time.created;
    else if (!current?.ts) patch.ts = ts;
    if (typeof payload.demo === "boolean") patch.demo = payload.demo;
    if (text(info.modelID)) patch.model = text(info.modelID);
    if (text(info.agent)) patch.agent = text(info.agent);
    const tokens = normalizeTokens(info.tokens, current?.tokens);
    if (tokens) patch.tokens = tokens;
    if (nonnegative(info.cost)) patch.cost = info.cost;
    if (nonnegative(time.completed)) patch.completed = true;
    state = upsertMessage(state, id, patch);
    if (
      ["aborted", "cancelled", "canceled"].includes(
        text(record(info.error).type),
      )
    ) {
      state = upsertMessage(state, id, { interrupted: true, completed: true });
      state = {
        ...state,
        messages: state.messages.filter(
          (message) => message.id !== `native-error:${id}`,
        ),
      };
    } else if (isRecord(info.error) || typeof info.error === "string") {
      state = reportError(
        state,
        `native-error:${id}`,
        errorText(info.error) || "OpenCode reported an error.",
        ts,
        demo,
      );
    }
  } else if (type === "message.part.updated") {
    const source = record(props.part);
    const id = text(source.id);
    const messageID = text(source.messageID);
    if (id && messageID && !state.nativeUserMessageIDs.includes(messageID)) {
      const current = state.messages.find(
        (message) => message.id === messageID,
      );
      state = upsertPart(
        state,
        messageID,
        normalizePart(
          source,
          current?.parts.find((part) => part.id === id),
        ),
      );
      if (!current?.ts) state = upsertMessage(state, messageID, { ts, demo });
    }
  } else if (type === "message.part.delta") {
    const messageID = text(props.messageID),
      id = text(props.partID);
    if (
      props.field === "text" &&
      typeof props.delta === "string" &&
      messageID &&
      id &&
      !state.nativeUserMessageIDs.includes(messageID)
    ) {
      const current = state.messages.find(
        (message) => message.id === messageID,
      );
      const existing = current?.parts.find((part) => part.id === id);
      state = upsertPart(
        state,
        messageID,
        {
          id,
          type: existing?.type || text(props.partType) || "text",
          text: props.delta,
        },
        true,
      );
      if (!current?.ts) state = upsertMessage(state, messageID, { ts, demo });
    }
  } else if (type === "message.removed") {
    const id = text(props.messageID);
    if (id)
      state = {
        ...state,
        messages: state.messages.filter(
          (item) => item.id !== id && item.id !== `native-error:${id}`,
        ),
      };
  } else if (type === "message.part.removed") {
    const current = state.messages.find((item) => item.id === props.messageID);
    if (current && text(props.partID))
      state = upsertMessage(state, current.id, {
        parts: current.parts.filter((item) => item.id !== props.partID),
      });
  } else if (type === "todo.updated" && Array.isArray(props.todos)) {
    state = {
      ...state,
      todos: props.todos
        .filter(isRecord)
        .filter((todo) => text(todo.content))
        .map((todo) => ({
          ...(text(todo.id) ? { id: text(todo.id) } : {}),
          content: text(todo.content),
          status: text(todo.status) || "pending",
          ...(text(todo.priority) ? { priority: text(todo.priority) } : {}),
        })),
    };
  } else if (type === "session.diff" && Array.isArray(props.diff)) {
    state = {
      ...state,
      diffs: props.diff
        .filter(isRecord)
        .filter((diff) => text(diff.file))
        .map((diff) => ({
          file: text(diff.file),
          ...(typeof diff.before === "string" ? { before: diff.before } : {}),
          ...(typeof diff.after === "string" ? { after: diff.after } : {}),
          ...(nonnegative(diff.additions) &&
          Number.isSafeInteger(diff.additions)
            ? { additions: diff.additions }
            : {}),
          ...(nonnegative(diff.deletions) &&
          Number.isSafeInteger(diff.deletions)
            ? { deletions: diff.deletions }
            : {}),
        })),
    };
  } else if (
    type === "permission.asked" ||
    type === "permission.updated" ||
    type === "question.asked"
  ) {
    const id = text(props.id);
    if (id) {
      const current = state.requests.find((item) => item.id === id);
      state = {
        ...state,
        requests: [
          ...state.requests.filter((item) => item.id !== id),
          {
            ...current,
            id,
            type: type.startsWith("question") ? "question" : "permission",
            data: { ...current?.data, ...props },
          },
        ],
      };
    }
  } else if (
    ["permission.replied", "question.replied", "question.rejected"].includes(
      type,
    )
  ) {
    const id = text(props.requestID) || text(props.id);
    if (id)
      state = {
        ...state,
        requests: state.requests.map((item) =>
          item.id === id ? { ...item, answered: true } : item,
        ),
      };
  } else if (type === "session.usage.updated") {
    state = {
      ...state,
      usage: {
        tokens: normalizeTokens(props.tokens),
        ...(nonnegative(props.cost) ? { cost: props.cost } : {}),
      },
    };
  } else if (type === "session.error") {
    state = reportError(
      state,
      key,
      errorText(props.error) ||
        text(props.message) ||
        "OpenCode reported an error.",
      ts,
      demo,
    );
  } else if (type === "session.idle") {
    state = { ...state, status: "idle" };
  } else if (type === "session.status") {
    const status = text(record(props.status).type);
    if (status)
      state = { ...state, status: status === "busy" ? "running" : status };
  }
  return state;
}

export function projectAgentEvents(events: StreamEvent[]): AgentState {
  return [...events]
    .filter(isRecord)
    .sort((a, b) => sequence(a.seq) - sequence(b.seq))
    .reduce(reduceAgentEvent, initialAgentState);
}
