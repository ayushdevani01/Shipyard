import { getApiBase } from "./api";
import { ApiError, type AgentOptions, type StreamEvent } from "./types";
async function agentRequest<T>(
  projectID: string,
  path: string,
  init?: RequestInit,
): Promise<T> {
  const response = await fetch(
    `${getApiBase()}/v1/projects/${encodeURIComponent(projectID)}/agent/${path}`,
    {
      ...init,
      credentials: "include",
      headers: { "Content-Type": "application/json", ...init?.headers },
    },
  );
  const body = await response.json();
  if (!response.ok)
    throw new ApiError(body.error ?? "Agent request failed", response.status);
  return body as T;
}
export function getAgentOptions(
  projectID: string,
  chatID?: string,
): Promise<AgentOptions> {
  return agentRequest(
    projectID,
    `options${chatID ? `?chatID=${encodeURIComponent(chatID)}` : ""}`,
  );
}
export function replyToAgent(
  projectID: string,
  action: string,
  payload: unknown,
): Promise<unknown> {
  return agentRequest(projectID, "action", {
    method: "POST",
    body: JSON.stringify({ action, payload }),
  });
}

export async function syncAgentSession(
  projectID: string,
  chatID?: string,
): Promise<StreamEvent[]> {
  const result = await agentRequest<{ events: unknown[] }>(
    projectID,
    "action",
    {
      method: "POST",
      body: JSON.stringify({ action: "session.sync", payload: { chatID } }),
    },
  );
  return (result.events ?? []).map((payload) => ({
    type: "agent_event",
    ts: Date.now(),
    payload,
  }));
}

export async function readSubagent(
  projectID: string,
  chatID: string,
  sessionID: string,
): Promise<StreamEvent[]> {
  const result = (await replyToAgent(projectID, "subagent.read", {
    chatID,
    sessionID,
  })) as { events: unknown[] };
  return (result.events ?? []).map((payload) => ({
    type: "agent_event",
    ts: Date.now(),
    payload,
  }));
}
