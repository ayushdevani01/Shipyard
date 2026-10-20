package agents

import (
	"reflect"
	"testing"
)

func TestBuildCodexArgs(t *testing.T) {
	got := buildCodexArgs("", "fix the bug")
	want := []string{
		"exec",
		"--sandbox", "danger-full-access",
		"--ephemeral",
		"--json",
		"--skip-git-repo-check",
		"fix the bug",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildCodexArgs() = %#v, want %#v", got, want)
	}
}

func TestBuildCodexArgsWithModel(t *testing.T) {
	got := buildCodexArgs("gpt-5.4-mini", "summarize the repo")
	want := []string{
		"exec",
		"--sandbox", "danger-full-access",
		"--ephemeral",
		"--json",
		"--skip-git-repo-check",
		"--model", "gpt-5.4-mini",
		"summarize the repo",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildCodexArgs() = %#v, want %#v", got, want)
	}
}

func TestBuildCodexArgsOmitsDeprecatedFullAuto(t *testing.T) {
	got := buildCodexArgs("m", "p")
	for _, arg := range got {
		if arg == "--full-auto" {
			t.Fatal("argv must not include deprecated --full-auto; use --sandbox")
		}
	}
}

// §9.22: do not use `codex run` or `--approval-mode`; sandbox flag is canonical.
func TestBuildCodexArgsRejectsStaleRunAndApprovalMode(t *testing.T) {
	got := buildCodexArgs("m", "p")
	if len(got) == 0 || got[0] != "exec" {
		t.Fatalf("argv[0] = %v, want exec (not run)", got)
	}
	for _, arg := range got {
		switch arg {
		case "run", "--approval-mode", "full-auto", "--full-auto":
			t.Fatalf("argv must not include stale %q; got %#v", arg, got)
		}
	}
	foundSandbox := false
	for i := 0; i+1 < len(got); i++ {
		if got[i] == "--sandbox" && got[i+1] == "danger-full-access" {
			foundSandbox = true
			break
		}
	}
	if !foundSandbox {
		t.Fatalf("argv missing --sandbox danger-full-access: %#v", got)
	}
}

func TestApplyCodexEnvFromMap(t *testing.T) {
	env := applyCodexEnv(map[string]string{EnvCodexAPIKey: "from-map"})
	if env[EnvCodexAPIKey] != "from-map" {
		t.Fatalf("%s = %q, want from-map", EnvCodexAPIKey, env[EnvCodexAPIKey])
	}
}

func TestApplyCodexEnvFallsBackToProcess(t *testing.T) {
	t.Setenv(EnvCodexAPIKey, "from-process")
	env := applyCodexEnv(nil)
	if env[EnvCodexAPIKey] != "from-process" {
		t.Fatalf("%s = %q, want from-process", EnvCodexAPIKey, env[EnvCodexAPIKey])
	}
}

func TestApplyCodexEnvMapWinsOverProcess(t *testing.T) {
	t.Setenv(EnvCodexAPIKey, "from-process")
	env := applyCodexEnv(map[string]string{EnvCodexAPIKey: "from-map"})
	if env[EnvCodexAPIKey] != "from-map" {
		t.Fatalf("%s = %q, want from-map", EnvCodexAPIKey, env[EnvCodexAPIKey])
	}
}

func TestApplyCodexEnvFallsBackToOpenAIKeyFromMap(t *testing.T) {
	t.Setenv(EnvCodexAPIKey, "")
	t.Setenv(EnvOpenAIAPIKey, "")
	env := applyCodexEnv(map[string]string{EnvOpenAIAPIKey: "sk-openai"})
	if env[EnvCodexAPIKey] != "sk-openai" {
		t.Fatalf("%s = %q, want sk-openai (mirrored from OPENAI_API_KEY)", EnvCodexAPIKey, env[EnvCodexAPIKey])
	}
}

func TestApplyCodexEnvFallsBackToOpenAIKeyFromProcess(t *testing.T) {
	t.Setenv(EnvCodexAPIKey, "")
	t.Setenv(EnvOpenAIAPIKey, "sk-process-openai")
	env := applyCodexEnv(nil)
	if env[EnvCodexAPIKey] != "sk-process-openai" {
		t.Fatalf("%s = %q, want sk-process-openai", EnvCodexAPIKey, env[EnvCodexAPIKey])
	}
}

func TestApplyCodexEnvPrefersCodexOverOpenAI(t *testing.T) {
	t.Setenv(EnvCodexAPIKey, "")
	t.Setenv(EnvOpenAIAPIKey, "")
	env := applyCodexEnv(map[string]string{
		EnvCodexAPIKey:  "codex-key",
		EnvOpenAIAPIKey: "openai-key",
	})
	if env[EnvCodexAPIKey] != "codex-key" {
		t.Fatalf("%s = %q, want codex-key", EnvCodexAPIKey, env[EnvCodexAPIKey])
	}
}
