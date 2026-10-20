package agents

import "context"

type codexProvider struct{}

func (codexProvider) Run(ctx context.Context, workDir, model, prompt string, env map[string]string, out chan<- Event) error {
	if shouldMock("codex") {
		return emitMockEvents(ctx, "codex", model, prompt, out)
	}

	env = MergeRunEnv(workDir, env)
	env = applyCodexEnv(env)
	return runCommand(ctx, "codex", buildCodexArgs(model, prompt), workDir, env, out)
}

// buildCodexArgs builds argv for official non-interactive mode:
//
//	codex exec [OPTIONS] [PROMPT]
//
// See https://developers.openai.com/codex/noninteractive
// Prefer explicit --sandbox over deprecated --full-auto.
// --skip-git-repo-check is required for MicroVM workspaces that may not be git repos.
func buildCodexArgs(model, prompt string) []string {
	args := []string{
		"exec",
		"--sandbox", "danger-full-access",
		"--ephemeral",
		"--json",
		"--skip-git-repo-check",
	}
	// --model / -m is supported by codex exec for per-run overrides.
	if model != "" {
		args = append(args, "--model", model)
	}
	args = append(args, prompt)
	return args
}

// applyCodexEnv ensures CODEX_API_KEY is present for automation auth
// (https://developers.openai.com/codex/noninteractive). Prefer the
// caller-supplied env map, then process env. When only OPENAI_API_KEY is
// present (control-plane secrets.env), mirror it into CODEX_API_KEY.
func applyCodexEnv(env map[string]string) map[string]string {
	if env == nil {
		env = map[string]string{}
	}
	if env[EnvCodexAPIKey] == "" {
		if v := getenv(EnvCodexAPIKey); v != "" {
			env[EnvCodexAPIKey] = v
		}
	}
	if env[EnvCodexAPIKey] == "" {
		if v := env[EnvOpenAIAPIKey]; v != "" {
			env[EnvCodexAPIKey] = v
		} else if v := getenv(EnvOpenAIAPIKey); v != "" {
			env[EnvCodexAPIKey] = v
		}
	}
	return env
}
