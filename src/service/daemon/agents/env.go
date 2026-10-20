package agents

import "os"

// Documented agent / daemon env keys. Values are usually injected from
// workDir/.shipyard/secrets.env (see LoadSecretsEnv) and/or the daemon process env.
const (
	// EnvMockAgents when "1" forces deterministic mock agent events (see runner.go).
	EnvMockAgents = "SHIPYARD_MOCK_AGENTS"

	// Claude: prefer OAuth from `claude setup-token`, else API key (see claude.go).
	EnvClaudeOAuthToken = "CLAUDE_CODE_OAUTH_TOKEN"
	EnvAnthropicAPIKey  = "ANTHROPIC_API_KEY"

	// Codex headless automation (`codex exec`). When missing, applyCodexEnv
	// mirrors OPENAI_API_KEY (control-plane injects both into secrets.env).
	EnvCodexAPIKey = "CODEX_API_KEY"

	// OpenAI / OpenCode provider material (also written by control-plane secrets).
	EnvOpenAIAPIKey = "OPENAI_API_KEY"

	// OpenCode serve HTTP (see src/service/daemon/opencode).
	EnvOpenCodeServePort      = "OPENCODE_SERVE_PORT"
	EnvOpenCodeServeURL       = "OPENCODE_SERVE_URL" // attach via `opencode run --attach`
	EnvOpenCodeServerPassword = "OPENCODE_SERVER_PASSWORD"
	EnvOpenCodeServerUsername = "OPENCODE_SERVER_USERNAME"
)

func getenv(key string) string {
	return os.Getenv(key)
}

// ClaudeAuthFromEnv returns the preferred Claude credential from the process env:
// CLAUDE_CODE_OAUTH_TOKEN if set, otherwise ANTHROPIC_API_KEY.
func ClaudeAuthFromEnv() (key, value string) {
	if v := getenv(EnvClaudeOAuthToken); v != "" {
		return EnvClaudeOAuthToken, v
	}
	if v := getenv(EnvAnthropicAPIKey); v != "" {
		return EnvAnthropicAPIKey, v
	}
	return "", ""
}
