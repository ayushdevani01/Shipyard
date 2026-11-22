import { EVENT_PAGE_SIZE } from "./session-feed";
import {
  ApiError,
  DeployResult,
  DeployStatus,
  Project,
  PromptRequest,
  RateLimitError,
  Session,
  SettingsInput,
  SettingsStatus,
  Template,
} from "./types";

export function getApiBase(): string {
  return process.env.NEXT_PUBLIC_API_URL ?? "/api";
}

function parseRetryAfter(header: string | null): number | undefined {
  if (!header) return undefined;
  const seconds = parseInt(header, 10);
  if (!Number.isNaN(seconds)) return seconds;
  const date = Date.parse(header);
  if (!Number.isNaN(date)) {
    return Math.max(0, Math.ceil((date - Date.now()) / 1000));
  }
  return undefined;
}

/** All REST routes passed to request() must be under /v1/. */
export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (!headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(`${getApiBase()}${path}`, {
    ...init,
    headers,
    credentials: "include",
  });

  if (res.status === 429) {
    throw new RateLimitError(parseRetryAfter(res.headers.get("Retry-After")));
  }

  if (!res.ok) {
    let message = res.statusText;
    try {
      const body = await res.json();
      message = body.error ?? body.message ?? message;
    } catch {
      try {
        message = (await res.text()) || message;
      } catch {
        /* ignore */
      }
    }
    throw new ApiError(message, res.status);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  if (!text) return undefined as T;
  return JSON.parse(text) as T;
}

function unwrapProject(raw: Project | { project: Project }): Project {
  if (raw && typeof raw === "object" && "project" in raw && raw.project) {
    return raw.project;
  }
  return raw as Project;
}

function unwrapSession(raw: Session | { session: Session }): Session {
  if (raw && typeof raw === "object" && "session" in raw && raw.session) {
    return raw.session;
  }
  return raw as Session;
}

function normalizeDeployStatus(raw: {
  status?: string;
  url?: string;
  deployUrl?: string;
  previewUrl?: string;
}): DeployStatus {
  const url = raw.deployUrl ?? raw.url ?? "";
  const status = raw.status ?? (url ? "deployed" : "none");
  return {
    status,
    url,
    deployUrl: url,
    previewUrl: raw.previewUrl,
  };
}

/** Derive a URL-safe slug from a display name (matches backend slugify rules). */
export function slugify(name: string): string {
  return name
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48)
    .replace(/-+$/g, "");
}

export const api = {
  listTemplates(): Promise<{ templates: Template[] }> {
    return request("/v1/templates");
  },

  listProjects(): Promise<{ projects: Project[] }> {
    return request("/v1/projects");
  },

  async getProject(id: string): Promise<Project> {
    const raw = await request<Project | { project: Project }>(
      `/v1/projects/${id}`,
    );
    return unwrapProject(raw);
  },

  async createProject(body: {
    name: string;
    template: string;
    designPreset?: string;
    slug?: string;
  }): Promise<Project> {
    const payload = {
      name: body.name,
      template: body.template,
      designPreset: body.designPreset,
      slug: body.slug || slugify(body.name),
    };
    const raw = await request<Project | { project: Project }>("/v1/projects", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    const project = unwrapProject(raw);
    if (!project?.id) {
      throw new ApiError("Create project response missing id", 500);
    }
    return project;
  },

  async startProject(id: string): Promise<Project> {
    const raw = await request<Project | { project: Project }>(
      `/v1/projects/${id}/start`,
      {
        method: "POST",
        body: "{}",
      },
    );
    return unwrapProject(raw);
  },

  async createSession(projectId: string): Promise<Session> {
    const raw = await request<Session | { session: Session }>(
      `/v1/projects/${projectId}/sessions`,
      {
        method: "POST",
        body: "{}",
      },
    );
    return unwrapSession(raw);
  },

  listSessions(projectId: string): Promise<{ sessions: Session[] }> {
    return request(`/v1/projects/${projectId}/sessions`);
  },

  async ensureSession(projectId: string): Promise<Session> {
    return request(`/v1/projects/${projectId}/session`, {
      method: "PUT",
      body: "{}",
    });
  },

  startPreview(projectId: string): Promise<{ url: string }> {
    return request(`/v1/projects/${projectId}/preview`, {
      method: "POST",
      body: "{}",
    });
  },

  sessionEvents(
    sessionId: string,
    after = 0,
    signal?: AbortSignal,
  ): Promise<{ events: import("./types").StreamEvent[]; running?: boolean }> {
    return request(`/v1/sessions/${encodeURIComponent(sessionId)}/events?after=${after}&limit=${EVENT_PAGE_SIZE}`, { signal, cache: "no-store" });
  },

  sendPrompt(
    _projectId: string,
    sessionId: string,
    body: PromptRequest,
  ): Promise<{ status: string }> {
    return request(`/v1/sessions/${sessionId}/prompt`, {
      method: "POST",
      body: JSON.stringify(body),
    });
  },

  /** Abort in-flight agent turn — matches POST /v1/sessions/{id}/abort. */
  abortSession(
    sessionId: string,
    reason = "user cancelled",
  ): Promise<{ status: string }> {
    return request(`/v1/sessions/${sessionId}/abort`, {
      method: "POST",
      body: JSON.stringify({ reason }),
    });
  },

  /** Normalize POST/GET/DELETE /v1/projects/{id}/deploy payloads. */
  normalizeDeployStatus,

  async deploy(projectId: string): Promise<DeployResult> {
    const raw = await request<{
      status?: string;
      url?: string;
      deployUrl?: string;
      previewUrl?: string;
    }>(`/v1/projects/${projectId}/deploy`, {
      method: "POST",
      body: "{}",
    });
    return normalizeDeployStatus(raw);
  },

  /** GET /v1/projects/{id}/deploy — status + URL without mutating. */
  async getDeployStatus(projectId: string): Promise<DeployStatus> {
    const raw = await request<{
      status?: string;
      url?: string;
      deployUrl?: string;
      previewUrl?: string;
    }>(`/v1/projects/${projectId}/deploy`);
    return normalizeDeployStatus(raw);
  },

  /** DELETE /v1/projects/{id}/deploy — stop published route and clear URL. */
  async undeploy(projectId: string): Promise<DeployStatus> {
    const raw = await request<{
      status?: string;
      url?: string;
      deployUrl?: string;
      previewUrl?: string;
    }>(`/v1/projects/${projectId}/deploy`, {
      method: "DELETE",
    });
    return normalizeDeployStatus(raw);
  },

  /** GET /v1/settings/keys — presence flags only; never returns plaintext. */
  getSettings(): Promise<SettingsStatus> {
    return request("/v1/settings/keys");
  },

  /**
   * PUT /v1/settings/keys — set or clear secrets.
   * Omit fields to leave unchanged; pass "" to delete. Response is status flags only.
   */
  updateSettings(body: SettingsInput): Promise<SettingsStatus> {
    return request("/v1/settings/keys", {
      method: "PUT",
      body: JSON.stringify(body),
    });
  },
};

export function wsSessionUrl(sessionId: string): string {
  const url = new URL(
    `${getApiBase().replace(/\/$/, "")}/v1/sessions/${sessionId}/ws`,
    window.location.origin,
  );
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  return url.toString();
}
