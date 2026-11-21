export interface Project {
  id: string;
  name: string;
  slug: string;
  template: string;
  previewUrl?: string;
  deployUrl?: string;
  microVmId?: string;
  status?: string;
  createdAt?: string;
  /** Persisted GitHub App installation (server-side; not the App private key). */
  githubInstallationId?: number;
  githubOwner?: string;
  githubRepo?: string;
  githubBranch?: string;
}

export interface Template {
  id: string;
  name: string;
  description: string;
  stack?: string[];
  category?: string;
  hasPreview?: boolean;
  livePreviewUrl?: string;
}

export interface Session {
  id: string;
  projectId: string;
  status: string;
  createdAt?: string;
}

export interface SettingsStatus {
  hasOpenAIKey: boolean;
  hasAnthropicKey: boolean;
  hasGeminiKey: boolean;
  hasClaudeOAuth: boolean;
}

/**
 * Body for PUT /v1/settings/keys — must match orch.SettingsKeysInput.
 * Omit a field to leave it unchanged; send "" to delete/clear that secret.
 * Responses never echo plaintext — only SettingsStatus booleans.
 */
export interface SettingsInput {
  openai?: string;
  anthropic?: string;
  gemini?: string;
  claudeOAuth?: string;
}

export interface DeployResult {
  status: "deployed" | "none" | string;
  url: string;
  deployUrl: string;
  previewUrl?: string;
}

/** GET/DELETE /v1/projects/{id}/deploy — matches orch.DeployStatus JSON. */
export type DeployStatus = DeployResult;

/** Element picker context — §9.22 requires file, line, col, tag. */
export interface ElementContext {
  file: string;
  line: number;
  col: number;
  tag: string;
  /** Bounded text snippet to distinguish rendered instances of the same source. */
  text?: string;
}

export type StreamEventType =
  | "user_message"
  | "agent_thinking"
  | "agent_message"
  | "agent_event"
  | "build_log"
  | "app_stdout"
  | "session_state"
  | "error"
  | "output_truncated";

export interface StreamEvent {
  id?: string;
  seq?: number;
  type: StreamEventType;
  payload: unknown;
  ts: number;
}

/** Supported agent backends — must match orch.PromptInput provider values: opencode|codex|claude. */
export type AgentProvider = "opencode" | "codex" | "claude";

/** Body for POST /v1/sessions/{id}/prompt — must match orch.PromptInput. */
export interface PromptRequest {
  text: string;
  elements?: ElementContext[];
  element?: {
    file: string;
    line: number;
    col: number;
    tag: string;
  };
  /** Must match orch.PromptInput provider: opencode|codex|claude. */
  provider?: AgentProvider;
  model?: string;
  variant?: string;
  agent?: string;
  command?: string;
  attachments?: PromptAttachment[];
}

export interface PromptAttachment {
  path?: string;
  mime: string;
  name: string;
  content?: string;
}

export interface AgentOptions {
  models: {
    id: string;
    name: string;
    provider?: string;
    variants?: string[];
    context?: number;
    output?: number;
    input?: string[];
    free?: boolean;
  }[];
  agents: { name: string; description?: string }[];
  commands: { name: string; description?: string }[];
  capabilities: {
    attachments?: boolean;
    permissions?: boolean;
    questions?: boolean;
    commands?: boolean;
    variants?: boolean;
  };
  demo?: boolean;
  available?: boolean;
  reason?: string;
  defaultModel?: string;
  defaultAgent?: string;
  defaultVariant?: string;
  freeOnly?: boolean;
}

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public retryAfter?: number,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export class RateLimitError extends ApiError {
  constructor(retryAfter?: number) {
    super("Rate limit exceeded. Please wait before retrying.", 429, retryAfter);
    this.name = "RateLimitError";
  }
}
