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

export interface WorkspaceCheckpoint {
  id: string;
  createdAt: string;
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
  action(projectId: string, action: "create" | "rename" | "delete" | "build" | "test" | "stop-preview", data?: { path?: string; name?: string; revision?: string }) {
    return workspaceRequest<WorkspaceFile>(projectId, "workspace-action", {
      method: "POST",
      body: JSON.stringify({ action, ...data }),
    });
  },
  checkpoints(projectId: string) {
    return workspaceRequest<{ checkpoints: WorkspaceCheckpoint[] }>(projectId, "checkpoints");
  },
  checkpoint(projectId: string) {
    return workspaceRequest<WorkspaceCheckpoint>(projectId, "checkpoints", { method: "POST" });
  },
  restore(projectId: string, checkpoint: string) {
    return workspaceRequest<{ undo: WorkspaceCheckpoint }>(projectId, `checkpoints/${encodeURIComponent(checkpoint)}/restore`, { method: "POST" });
  },
  async download(projectId: string, slug: string) {
    const response = await fetch(`${getApiBase()}/v1/projects/${encodeURIComponent(projectId)}/export.zip`, {
      credentials: "include",
      cache: "no-store",
    });
    if (!response.ok) {
      const error = await response.json().catch(() => ({})) as { error?: string };
      throw new ApiError(error.error ?? "ZIP download failed", response.status);
    }
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement("a");
    link.href = url;
    link.download = `${slug}.zip`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  },
};
