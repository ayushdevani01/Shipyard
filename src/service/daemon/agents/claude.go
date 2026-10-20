package agents

import (
	"context"
	"strconv"
)

const claudeDefaultMaxTurns = 15

type claudeProvider struct{}

func (claudeProvider) Run(ctx context.Context, workDir, model, prompt string, env map[string]string, out chan<- Event) error {
	if shouldMock("claude") {
		return emitMockEvents(ctx, "claude", model, prompt, out)
	}

	// Credential preference runs inside runCommand after the final secrets.env
	// merge (see PrepareClaudeRunEnv). Injecting earlier is undone when MergeRunEnv
	// reloads ANTHROPIC_API_KEY from secrets.env — delete does not beat remesh.
	args := BuildClaudeArgs(model, prompt, claudeDefaultMaxTurns)
	return runCommand(ctx, "claude", args, workDir, env, out)
}

// PrepareClaudeRunEnv merges workDir/.shipyard/secrets.env then applies Claude
// credential preference (OAuth over API key). Must run after the final secrets
// merge so secrets.env cannot reintroduce the non-preferred key.
func PrepareClaudeRunEnv(workDir string, env map[string]string) map[string]string {
	return InjectClaudeCredentials(MergeRunEnv(workDir, env))
}

// BuildClaudeArgs builds non-interactive Claude Code CLI argv per
// https://code.claude.com/docs/en/cli:
//
//	claude [--model M] --permission-mode bypassPermissions --output-format json --max-turns N -p <prompt>
//
// --dangerously-skip-permissions is equivalent to --permission-mode bypassPermissions;
// we keep the explicit permission-mode form.
//
// We intentionally omit --bare. Bare mode skips CLAUDE.md, hooks, skills, plugins,
// MCP servers, and auto memory for faster scripted starts, leaving only Bash / file
// read / file edit. Shipyard MicroVM runs rely on project CLAUDE.md / AGENTS.md and
// full tool discovery; official guidance also advises against --bare with
// subscription OAuth (CLAUDE_CODE_OAUTH_TOKEN from `claude setup-token`).
func BuildClaudeArgs(model, prompt string, maxTurns int) []string {
	if maxTurns <= 0 {
		maxTurns = claudeDefaultMaxTurns
	}
	args := []string{
		"--permission-mode", "bypassPermissions",
		"--output-format", "json",
		"--max-turns", strconv.Itoa(maxTurns),
		"-p", prompt,
	}
	if model != "" {
		args = append([]string{"--model", model}, args...)
	}
	return args
}

// InjectClaudeCredentials ensures Claude auth env vars are set for the CLI.
//
// Auth sources (prefer OAuth when both are available):
//  1. CLAUDE_CODE_OAUTH_TOKEN — long-lived token from `claude setup-token` (CI / MicroVMs)
//  2. ANTHROPIC_API_KEY — Anthropic API key fallback
//
// Values already present in env win over the process environment for the same key;
// across keys, OAuth always wins over the API key.
func InjectClaudeCredentials(env map[string]string) map[string]string {
	if env == nil {
		env = map[string]string{}
	}

	oauth := env[EnvClaudeOAuthToken]
	if oauth == "" {
		oauth = getenv(EnvClaudeOAuthToken)
	}
	apiKey := env[EnvAnthropicAPIKey]
	if apiKey == "" {
		apiKey = getenv(EnvAnthropicAPIKey)
	}

	delete(env, EnvClaudeOAuthToken)
	delete(env, EnvAnthropicAPIKey)
	if oauth != "" {
		env[EnvClaudeOAuthToken] = oauth
		return env
	}
	if apiKey != "" {
		env[EnvAnthropicAPIKey] = apiKey
	}
	return env
}
