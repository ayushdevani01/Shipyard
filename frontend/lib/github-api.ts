import { getApiBase, request } from "./api";

export type GitHubPurpose = "import" | "publish";
export interface GitHubAppStatus {
  configured: boolean;
  connected: boolean;
  installUrl: string;
}
export interface GitHubStatus {
  signedIn: boolean;
  import: GitHubAppStatus;
  publish: GitHubAppStatus;
}
export interface GitHubRepository {
  id: number;
  full_name: string;
  name: string;
  default_branch: string;
  private: boolean;
}

export const githubApi = {
  status: () => request<GitHubStatus>("/v1/github/status"),
  repositories: (purpose: GitHubPurpose) =>
    request<{ repositories: GitHubRepository[] }>(
      `/v1/github/${purpose}/repositories`,
    ),
  head: (id: number) =>
    request<{ sha: string; branch: string }>(
      `/v1/github/publish/head?repositoryId=${id}`,
    ),
  import: (repositoryId: number, name: string) =>
    request<{ id: string; name: string }>("/v1/github/import", {
      method: "POST",
      body: JSON.stringify({ repositoryId, name }),
    }),
  publish: (
    projectId: string,
    body: {
      repositoryId?: number;
      expectedHead?: string;
      newName?: string;
      message: string;
    },
  ) =>
    request<{ sha: string; url: string; branch: string }>(
      `/v1/projects/${encodeURIComponent(projectId)}/github/publish`,
      { method: "POST", body: JSON.stringify(body) },
    ),
  disconnect: (purpose: GitHubPurpose) =>
    request<void>(`/v1/github/${purpose}/connection`, { method: "DELETE" }),
  authorizeUrl: (purpose: GitHubPurpose, returnPath: string) =>
    `${getApiBase()}/v1/github/${purpose}/authorize?return=${encodeURIComponent(returnPath)}`,
};
