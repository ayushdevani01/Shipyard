import { request } from "./api";
import { ApiError } from "./types";
import { beginWebsiteOperation, clearWebsiteOperation } from "./website-operation";

export interface WebsiteVersion {
  id: string;
  status: "queued" | "building" | "ready" | "failed";
  createdAt: string;
  finishedAt?: string;
  log: string;
  error?: string;
}

export interface WebsiteStatus {
  available: boolean;
  supported: boolean;
  reason?: string;
  url: string;
  activeId: string;
  versions: WebsiteVersion[];
  provider?: "static" | "launchpad";
  repositoryId?: number;
  branch?: string;
  canRollback?: boolean;
  canUnpublish?: boolean;
  operation?: { operationId: string; phase: string; deploymentId?: string; commitSha?: string; error?: string };
}

const path = (projectId: string) => `/v1/projects/${encodeURIComponent(projectId)}/website`;

async function launchpadPublish(projectId: string, repositoryId: number, retry = "") {
  const operation = beginWebsiteOperation(projectId, repositoryId, retry);
  try {
    const result = await request<WebsiteStatus>(retry ? `${path(projectId)}/${encodeURIComponent(retry)}/retry` : path(projectId), {
      method: "POST", body: JSON.stringify({ repositoryId, operationId: operation.operationId }),
    });
    clearWebsiteOperation(projectId, operation.operationId);
    return result;
  } catch (cause) {
    // Network/5xx responses are uncertain. Reuse the ID on the next attempt.
    if (cause instanceof ApiError && [400, 401, 403, 404, 422].includes(cause.status)) clearWebsiteOperation(projectId, operation.operationId);
    throw cause;
  }
}

export const websiteApi = {
  status: (projectId: string) => request<WebsiteStatus>(path(projectId)),
  publish: (projectId: string) => request<WebsiteStatus>(path(projectId), { method: "POST", body: "{}" }),
  unpublish: (projectId: string) => request<WebsiteStatus>(path(projectId), { method: "DELETE" }),
  activate: (projectId: string, version: string) => request<WebsiteStatus>(`${path(projectId)}/${encodeURIComponent(version)}/activate`, { method: "POST", body: "{}" }),
  launchpadPublish,
  retry: (projectId: string, version: string, repositoryId: number) => launchpadPublish(projectId, repositoryId, version),
};
