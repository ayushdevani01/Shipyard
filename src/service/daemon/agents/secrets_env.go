package agents

import (
	"os"
	"path/filepath"
	"strings"
)

// LoadSecretsEnv reads KEY=value lines from workDir/.shipyard/secrets.env.
func LoadSecretsEnv(workDir string) map[string]string {
	if workDir == "" {
		return nil
	}
	path := filepath.Join(workDir, ".shipyard", "secrets.env")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	env := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok || key == "" {
			continue
		}
		env[key] = val
	}
	if len(env) == 0 {
		return nil
	}
	return env
}

// MergeRunEnv merges secrets from workDir/.shipyard/secrets.env into env.
// Caller-provided values win on key conflicts.
func MergeRunEnv(workDir string, env map[string]string) map[string]string {
	secrets := LoadSecretsEnv(workDir)
	if len(secrets) == 0 {
		return env
	}
	out := make(map[string]string, len(secrets)+len(env))
	for k, v := range secrets {
		out[k] = v
	}
	for k, v := range env {
		out[k] = v
	}
	return out
}
