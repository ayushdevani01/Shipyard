import { getApiBase } from "./api";
import { ApiError } from "./types";

export interface WorkspaceEntry {
  path: string;
  kind: "file" | "directory";
  size: number;
}

export interface WorkspaceFile {
  path: string;
  content: string;
  revision: string;
}

async function workspaceRequest<T>(projectId: string, route: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body) headers.set("Content-Type", "application/json");
  const response = await fetch(`${getApiBase()}/v1/projects/${encodeURIComponent(projectId)}/${route}`, {
    ...init,
    headers,
    credentials: "include",
    cache: "no-store",
  });
  if (!response.ok) {
    const error = await response.json().catch(() => ({})) as { error?: string };
    throw new ApiError(error.error ?? "Workspace request failed", response.status);
  }
  return response.json() as Promise<T>;
}

export const workspaceApi = {
  list(projectId: string, signal?: AbortSignal) {
    return workspaceRequest<{ entries: WorkspaceEntry[]; truncated: boolean }>(projectId, "files", { signal });
  },
  read(projectId: string, path: string, signal?: AbortSignal) {
    return workspaceRequest<WorkspaceFile>(projectId, `file?path=${encodeURIComponent(path)}`, { signal });
  },
  write(projectId: string, file: WorkspaceFile) {
    return workspaceRequest<WorkspaceFile>(projectId, `file?path=${encodeURIComponent(file.path)}`, {
      method: "PUT",
      body: JSON.stringify({ content: file.content, revision: file.revision }),
    });
  },
};
