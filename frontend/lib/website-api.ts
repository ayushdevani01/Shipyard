import { request } from "./api";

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
}

const path = (projectId: string) => `/v1/projects/${encodeURIComponent(projectId)}/website`;

export const websiteApi = {
  status: (projectId: string) => request<WebsiteStatus>(path(projectId)),
  publish: (projectId: string) => request<WebsiteStatus>(path(projectId), { method: "POST", body: "{}" }),
  unpublish: (projectId: string) => request<WebsiteStatus>(path(projectId), { method: "DELETE" }),
  activate: (projectId: string, version: string) => request<WebsiteStatus>(`${path(projectId)}/${encodeURIComponent(version)}/activate`, { method: "POST", body: "{}" }),
};
